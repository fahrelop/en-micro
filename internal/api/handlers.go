package api

import (
	"crypto/subtle"
	"encoding/csv"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/fahrelop/en-micro/internal/blob"
	"github.com/fahrelop/en-micro/internal/dataset"
	"github.com/fahrelop/en-micro/internal/export"
	"github.com/fahrelop/en-micro/internal/fleet"
	"github.com/fahrelop/en-micro/internal/store"
)

func subtleEq(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// ---------- datasets ----------

func (s *Server) listDatasets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, next, err := s.Store.ListDatasets(r.Context(), q.Get("status"), q.Get("q"), limit(r), q.Get("cursor"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, page(items, next))
}

func (s *Server) getDataset(w http.ResponseWriter, r *http.Request) {
	d, err := s.Store.GetDataset(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, d)
}

func (s *Server) sampleDataset(w http.ResponseWriter, r *http.Request) {
	n := 20
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v > 0 {
		n = min(v, 1000)
	}
	hosts, err := s.Store.SampleDomains(r.Context(), r.PathValue("id"), n)
	if err != nil {
		s.fail(w, err)
		return
	}
	if hosts == nil {
		hosts = []string{}
	}
	writeJSON(w, 200, map[string]any{"domains": hosts})
}

func (s *Server) deleteDataset(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteDataset(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "dataset.delete", r.PathValue("id"), nil)
	w.WriteHeader(204)
}

// multipartFile streams the "file" part to a temp file and collects small
// text fields, without buffering the upload in memory.
func (s *Server) multipartFile(r *http.Request) (path, filename string, fields map[string]string, err error) {
	mr, err := r.MultipartReader()
	if err != nil {
		return "", "", nil, badRequest("expected multipart/form-data")
	}
	fields = map[string]string{}
	for {
		var part *multipart.Part
		part, err = mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", "", nil, badRequest("bad multipart: %v", err)
		}
		if part.FormName() == "file" {
			filename = filepath.Base(part.FileName())
			path, err = s.Importer.SaveTemp(part, filename)
			if err != nil {
				return "", "", nil, err
			}
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(part, 4096))
		fields[part.FormName()] = strings.TrimSpace(string(b))
	}
	if path == "" {
		return "", "", nil, badRequest("missing file part")
	}
	return path, filename, fields, nil
}

func (s *Server) previewDataset(w http.ResponseWriter, r *http.Request) {
	path, name, _, err := s.multipartFile(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer os.Remove(path)
	p, err := dataset.MakePreview(path, name)
	if err != nil {
		s.fail(w, badRequest("%v", err))
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) uploadDataset(w http.ResponseWriter, r *http.Request) {
	path, name, fields, err := s.multipartFile(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	title := fields["name"]
	if title == "" {
		title = strings.TrimSuffix(strings.TrimSuffix(name, ".gz"), filepath.Ext(strings.TrimSuffix(name, ".gz")))
	}
	ds, err := s.Store.CreateDataset(r.Context(), title, "upload", map[string]string{"filename": name, "column": fields["column"]})
	if err != nil {
		os.Remove(path)
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "dataset.upload", ds.ID, map[string]string{"filename": name})
	go s.Importer.ImportFile(s.BG, ds, path, name, fields["column"])
	writeJSON(w, 202, ds)
}

type s3Item struct {
	blob.Object
	Name              string  `json:"name"`
	Format            string  `json:"format"`
	Compressed        bool    `json:"compressed"`
	ImportedDatasetID *string `json:"imported_dataset_id"`
}

func (s *Server) listS3(w http.ResponseWriter, r *http.Request) {
	objs, next, err := s.Blob.List(r.Context(), blob.DatasetPrefix, r.URL.Query().Get("cursor"), 1000)
	if err != nil {
		s.fail(w, err)
		return
	}
	items := []s3Item{}
	for _, o := range objs {
		name := o.Key[strings.LastIndex(o.Key, "/")+1:]
		low := strings.ToLower(name)
		if strings.HasSuffix(low, ".manifest.json") {
			continue
		}
		format := ""
		switch {
		case strings.Contains(low, "domain-vertices"):
			format = string(dataset.FormatVertices)
		case strings.HasSuffix(low, ".csv"), strings.HasSuffix(low, ".csv.gz"):
			format = "csv"
		case strings.HasSuffix(low, ".txt"), strings.HasSuffix(low, ".txt.gz"):
			format = "txt"
		default:
			continue
		}
		id, _ := s.Store.DatasetByKey(r.Context(), o.Key)
		items = append(items, s3Item{Object: o, Name: name, Format: format, Compressed: strings.HasSuffix(low, ".gz"), ImportedDatasetID: id})
	}
	writeJSON(w, 200, page(items, next))
}

func (s *Server) importS3(w http.ResponseWriter, r *http.Request) {
	var in struct{ Key, Name string }
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	if !strings.HasPrefix(in.Key, blob.DatasetPrefix) || strings.Contains(in.Key, "..") {
		s.fail(w, badRequest("key must be inside %s", blob.DatasetPrefix))
		return
	}
	if _, _, err := s.Blob.Head(r.Context(), in.Key); err != nil {
		s.fail(w, err)
		return
	}
	if in.Name == "" {
		in.Name = strings.SplitN(in.Key[strings.LastIndex(in.Key, "/")+1:], ".", 2)[0]
	}
	ds, err := s.Store.CreateDataset(r.Context(), in.Name, "s3", map[string]string{"s3_key": in.Key})
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "dataset.import_s3", ds.ID, map[string]string{"key": in.Key})
	go s.Importer.ImportObject(s.BG, ds, in.Key)
	writeJSON(w, 202, ds)
}

func (s *Server) importURL(w http.ResponseWriter, r *http.Request) {
	var in struct{ URL, Name string }
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	if !strings.HasPrefix(in.URL, "https://") && !strings.HasPrefix(in.URL, "http://") {
		s.fail(w, badRequest("url must be http(s)"))
		return
	}
	if in.Name == "" {
		in.Name = "feed"
	}
	ds, err := s.Store.CreateDataset(r.Context(), in.Name, "url", map[string]string{"url": in.URL})
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "dataset.import_url", ds.ID, map[string]string{"url": in.URL})
	go s.Importer.ImportURL(s.BG, ds, in.URL)
	writeJSON(w, 202, ds)
}

// ---------- campaigns ----------

func (s *Server) listCampaigns(w http.ResponseWriter, r *http.Request) {
	items, next, err := s.Store.ListCampaigns(r.Context(), r.URL.Query().Get("status"), limit(r), r.URL.Query().Get("cursor"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, page(items, next))
}

func (s *Server) createCampaign(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name       string                `json:"name"`
		DatasetIDs []string              `json:"dataset_ids"`
		Options    store.CampaignOptions `json:"options"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	if in.Name == "" {
		in.Name = "scan " + time.Now().UTC().Format("2006-01-02 15:04")
	}
	c, err := s.Store.CreateCampaign(r.Context(), in.Name, in.DatasetIDs, in.Options)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "campaign.create", c.ID, in)
	writeJSON(w, 201, c)
}

func (s *Server) getCampaign(w http.ResponseWriter, r *http.Request) {
	c, err := s.Store.GetCampaign(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, c)
}

func (s *Server) campaignAction(w http.ResponseWriter, r *http.Request) {
	action := r.PathValue("action")
	if action != "pause" && action != "resume" && action != "stop" {
		writeErr(w, 404, "not_found", "unknown action")
		return
	}
	c, err := s.Store.SetCampaignStatus(r.Context(), r.PathValue("id"), action)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "campaign."+action, c.ID, nil)
	writeJSON(w, 200, c)
}

func (s *Server) timeseries(w http.ResponseWriter, r *http.Request) {
	minutes, err := strconv.Atoi(r.URL.Query().Get("minutes"))
	if err != nil || minutes <= 0 {
		minutes = 60
	}
	pts, err := s.Store.Timeseries(r.Context(), r.PathValue("id"), min(minutes, 7*24*60))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"points": pts})
}

// ---------- results ----------

func (s *Server) listResults(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, next, err := s.Store.ListResults(r.Context(), q.Get("campaign_id"), q.Get("outcome"), q.Get("q"), limit(r), q.Get("cursor"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, page(items, next))
}

func wpFilter(r *http.Request) store.WPFilter {
	q := r.URL.Query()
	return store.WPFilter{Verdict: q.Get("verdict"), Version: q.Get("version"), Component: q.Get("component"), Q: q.Get("q")}
}

func (s *Server) listWordPress(w http.ResponseWriter, r *http.Request) {
	items, next, err := s.Store.ListWordPress(r.Context(), wpFilter(r), limit(r), r.URL.Query().Get("cursor"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, page(items, next))
}

func (s *Server) wpSummary(w http.ResponseWriter, r *http.Request) {
	sum, err := s.Store.WordPressSummary(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, sum)
}

func (s *Server) wpCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="wordpress-`+time.Now().UTC().Format("20060102")+`.csv"`)
	cw := csv.NewWriter(w)
	cw.Write([]string{"host", "verdict", "version", "components", "ip", "server", "first_seen", "last_seen"})
	str := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	err := s.Store.IterWordPress(r.Context(), wpFilter(r), func(row store.WPRow) error {
		return cw.Write([]string{row.Host, row.Verdict, str(row.Version), strings.Join(row.Components, " "), str(row.IP), str(row.Server),
			row.FirstSeen.Format(time.RFC3339), row.LastSeen.Format(time.RFC3339)})
	})
	cw.Flush()
	if err != nil {
		s.Log.Error("csv export", "err", err)
	}
}

// ---------- exports ----------

func (s *Server) listExports(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListExports(r.Context(), limit(r))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, page(items, ""))
}

func (s *Server) createExport(w http.ResponseWriter, r *http.Request) {
	var in struct{ Kind string }
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	if in.Kind == "" {
		in.Kind = export.KindWordPress
	}
	if in.Kind != export.KindWordPress {
		s.fail(w, badRequest("unsupported kind %q", in.Kind))
		return
	}
	ex, err := s.Store.CreateExport(r.Context(), in.Kind)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "export.create", ex.ID, nil)
	go s.Exporter.Run(s.BG, ex)
	writeJSON(w, 202, ex)
}

func (s *Server) getExport(w http.ResponseWriter, r *http.Request) {
	ex, err := s.Store.GetExport(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, ex)
}

// ---------- agents ----------

func (s *Server) listAgents(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListAgents(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, page(items, ""))
}

func (s *Server) createAgent(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	if in.Name == "" {
		s.fail(w, badRequest("name is required"))
		return
	}
	a, tok, err := s.Store.CreateAgent(r.Context(), in.Name, nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "agent.create", a.ID, nil)
	writeJSON(w, 201, map[string]any{"agent": a, "token": tok})
}

func (s *Server) deleteAgent(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.RevokeAgent(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "agent.revoke", r.PathValue("id"), nil)
	w.WriteHeader(204)
}

// ---------- fleet ----------

func (s *Server) fleetStatus(w http.ResponseWriter, r *http.Request) {
	v, err := s.Fleet.Status(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) fleetOptions(w http.ResponseWriter, r *http.Request) {
	o, err := s.Fleet.GetOptions(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, o)
}

func (s *Server) fleetCreate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Count  int    `json:"count"`
		Region string `json:"region"`
		Size   string `json:"size"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	if in.Count == 0 {
		in.Count = 1
	}
	ds, err := s.Fleet.Create(r.Context(), in.Count, in.Region, in.Size, actor(r))
	if err != nil && len(ds) == 0 {
		s.fail(w, err)
		return
	}
	out := map[string]any{"droplets": ds}
	if err != nil {
		out["error"] = err.Error() // partial success
	}
	writeJSON(w, 202, out)
}

func dropletID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, badRequest("invalid droplet id")
	}
	return id, nil
}

func (s *Server) fleetDelete(w http.ResponseWriter, r *http.Request) {
	id, err := dropletID(r)
	if err == nil {
		err = s.Fleet.Delete(r.Context(), id, actor(r))
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(202)
}

func (s *Server) fleetAction(w http.ResponseWriter, r *http.Request) {
	var in struct{ Type string }
	id, err := dropletID(r)
	if err == nil {
		err = decode(r, &in)
	}
	if err == nil && in.Type != "reboot" && in.Type != "replace" && in.Type != "upgrade_agent" {
		err = badRequest("type must be reboot, replace or upgrade_agent")
	}
	if err == nil {
		err = s.Fleet.Act(r.Context(), id, in.Type, actor(r))
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(202)
}

func (s *Server) fleetScale(w http.ResponseWriter, r *http.Request) {
	var in struct{ Count int }
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	if in.Count < 0 || in.Count > 200 {
		s.fail(w, badRequest("count must be 0..200"))
		return
	}
	c, d, err := s.Fleet.Scale(r.Context(), in.Count, actor(r))
	if err != nil && c == 0 && d == 0 {
		s.fail(w, err)
		return
	}
	writeJSON(w, 202, map[string]int{"creating": c, "deleting": d})
}

func (s *Server) fleetSettings(w http.ResponseWriter, r *http.Request) {
	cur, err := s.Fleet.GetSettings(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := decode(r, &cur); err != nil { // partial update merges into current
		s.fail(w, err)
		return
	}
	if err := s.Fleet.PutSettings(r.Context(), cur); err != nil {
		s.fail(w, badRequest("%v", err))
		return
	}
	s.Store.Audit(r.Context(), actor(r), "fleet.settings", "", cur)
	writeJSON(w, 200, cur)
}

func (s *Server) fleetToken(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.Fleet.SetToken(r.Context(), in.Token); err != nil {
		s.fail(w, badRequest("%v", err))
		return
	}
	s.Store.Audit(r.Context(), actor(r), "fleet.token", "", nil) // never log the token
	w.WriteHeader(204)
}

var _ = fleet.Tag

// ---------- settings, opt-out, audit ----------

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.GetSettings(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, st)
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	cur, err := s.Store.GetSettings(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	if err := decode(r, &cur); err != nil {
		s.fail(w, err)
		return
	}
	if cur.PerIPLimit < 1 || cur.PerIPLimit > 64 || cur.TimeoutMS < 1000 || cur.TimeoutMS > 60000 || cur.MaxBodyKB < 8 || cur.MaxBodyKB > 1024 {
		s.fail(w, badRequest("per_ip_limit 1..64, timeout_ms 1000..60000, max_body_kb 8..1024"))
		return
	}
	if err := s.Store.PutJSON(r.Context(), "scan", cur); err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "settings.update", "", cur)
	writeJSON(w, 200, cur)
}

func (s *Server) listOptOut(w http.ResponseWriter, r *http.Request) {
	cursor, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	items, err := s.Store.ListOptOut(r.Context(), r.URL.Query().Get("q"), limit(r), cursor)
	if err != nil {
		s.fail(w, err)
		return
	}
	next := ""
	if len(items) == limit(r) {
		next = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	writeJSON(w, 200, page(items, next))
}

func (s *Server) addOptOut(w http.ResponseWriter, r *http.Request) {
	var in struct{ Pattern, Reason string }
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	p, ok := dataset.Normalize(in.Pattern)
	if !ok {
		s.fail(w, badRequest("pattern must be a domain name"))
		return
	}
	o, err := s.Store.AddOptOut(r.Context(), p, in.Reason)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "optout.add", p, nil)
	writeJSON(w, 201, o)
}

func (s *Server) deleteOptOut(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		s.fail(w, badRequest("invalid id"))
		return
	}
	if err := s.Store.DeleteOptOut(r.Context(), id); err != nil {
		s.fail(w, err)
		return
	}
	s.Store.Audit(r.Context(), actor(r), "optout.delete", r.PathValue("id"), nil)
	w.WriteHeader(204)
}

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	cursor, _ := strconv.ParseInt(r.URL.Query().Get("cursor"), 10, 64)
	items, err := s.Store.ListAudit(r.Context(), limit(r), cursor)
	if err != nil {
		s.fail(w, err)
		return
	}
	next := ""
	if len(items) == limit(r) {
		next = strconv.FormatInt(items[len(items)-1].ID, 10)
	}
	writeJSON(w, 200, page(items, next))
}

// verifyCampaign runs the reconciliation checks (store.VerifyCampaign).
// Only meaningful once the campaign is finished; earlier it reports which
// checks still fail.
func (s *Server) verifyCampaign(w http.ResponseWriter, r *http.Request) {
	rec, err := s.Store.VerifyCampaign(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, rec)
}
