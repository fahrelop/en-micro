"use client";
import Link from "next/link";
import { useState } from "react";
import { keys, useAction, useAgents } from "@/lib/api/hooks";
import { createAgent, deleteAgent } from "@/lib/api/endpoints";
import type { Agent, CreatedAgent } from "@/lib/api/schemas";
import { Button, Card, ConfirmDialog, CopyField, Dialog, ErrorNote, Field, Input, PageHeader, Stat, useToast } from "@/components/ui";
import { DataTable, Mono, OnlineBadge } from "@/components/domain";
import { ago, rate } from "@/lib/format";

export default function AgentsPage() {
  const toast = useToast();
  const { data, error, isLoading } = useAgents();
  const agents = data?.items ?? [];
  const [adding, setAdding] = useState(false);
  const [revoking, setRevoking] = useState<Agent | null>(null);
  const revoke = useAction((id: string) => deleteAgent(id), [keys.agents, keys.fleet, keys.stats], () => {
    toast(`Revoked ${revoking?.name}`);
    setRevoking(null);
  });
  const online = agents.filter((a) => a.online);

  return (
    <>
      <PageHeader
        title="Agents"
        subtitle={
          <>
            Scan processes. Droplet agents are managed on the <Link href="/fleet" className="text-indigo-600 hover:underline">Fleet</Link> page; add manual agents for
            your own servers here.
          </>
        }
        actions={
          <Button variant="primary" onClick={() => setAdding(true)}>
            Add manual agent
          </Button>
        }
      />
      <div className="mb-6 grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Stat label="Online" value={`${online.length} / ${agents.length}`} tone={online.length < agents.length ? "warn" : "default"} />
        <Stat label="Hosts / second" value={rate(online.reduce((s, a) => s + a.hosts_per_second, 0))} />
        <Stat label="Leased hosts" value={online.reduce((s, a) => s + a.leased, 0).toLocaleString("en-US")} />
        <Stat label="Network in" value={`${rate(online.reduce((s, a) => s + a.net_mbps.rx, 0), 0)} Mbps`} />
      </div>
      <Card pad={false}>
        <DataTable
          rows={agents}
          rowKey={(a) => a.id}
          isLoading={isLoading}
          error={error}
          empty="No agents. Create droplets on the Fleet page or add a manual agent."
          columns={[
            {
              header: "Agent",
              cell: (a) => (
                <div>
                  <div className="font-medium text-slate-900">{a.name}</div>
                  <Mono className="text-slate-400">{a.droplet_id ? `droplet ${a.droplet_id}` : "manual"} · {a.ip || "no IP yet"}</Mono>
                </div>
              ),
            },
            { header: "Status", cell: (a) => <OnlineBadge online={a.online} /> },
            { header: "Heartbeat", cell: (a) => <span className="whitespace-nowrap text-slate-500">{a.last_heartbeat ? ago(a.last_heartbeat) : "never"}</span> },
            { header: "Version", cell: (a) => <Mono>{a.version || "—"}</Mono> },
            { header: "Hosts/s", align: "right", cell: (a) => (a.online ? rate(a.hosts_per_second) : "—") },
            { header: "CPU", align: "right", cell: (a) => (a.online ? `${Math.round(a.cpu_percent)}%` : "—") },
            { header: "Mem", align: "right", cell: (a) => (a.online ? `${Math.round(a.mem_percent)}%` : "—") },
            { header: "Net rx / tx", align: "right", cell: (a) => (a.online ? `${rate(a.net_mbps.rx, 0)} / ${rate(a.net_mbps.tx, 0)} Mbps` : "—") },
            { header: "Concurrency", align: "right", cell: (a) => <span className="text-xs text-slate-500">dns {a.concurrency.dns} · http {a.concurrency.http}</span> },
            {
              header: "",
              align: "right",
              cell: (a) => (
                <Button size="sm" variant="danger" onClick={() => setRevoking(a)}>
                  Revoke
                </Button>
              ),
            },
          ]}
        />
      </Card>

      <AddAgentDialog open={adding} onClose={() => setAdding(false)} />
      <ConfirmDialog
        open={!!revoking}
        onClose={() => {
          setRevoking(null);
          revoke.reset();
        }}
        onConfirm={() => revoking && revoke.mutate(revoking.id)}
        title="Revoke agent?"
        confirmLabel="Revoke"
        danger
        busy={revoke.isPending}
        error={revoke.error}
      >
        <p>
          <strong>{revoking?.name}</strong>’s token is revoked and the agent can no longer take work.
          {revoking?.droplet_id ? " This doesn’t delete its droplet; do that on the Fleet page." : ""}
        </p>
      </ConfirmDialog>
    </>
  );
}

function AddAgentDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [name, setName] = useState("");
  const [created, setCreated] = useState<CreatedAgent | null>(null);
  const create = useAction(() => createAgent(name), [keys.agents, keys.stats], setCreated);
  const close = () => {
    setName("");
    setCreated(null);
    create.reset();
    onClose();
  };
  return (
    <Dialog
      open={open}
      onClose={close}
      title={created ? "Agent created" : "Add manual agent"}
      footer={
        created ? (
          <Button variant="primary" onClick={close}>
            I’ve saved the token
          </Button>
        ) : (
          <>
            <Button onClick={close}>Cancel</Button>
            <Button variant="primary" busy={create.isPending} disabled={!name} onClick={() => create.mutate(undefined)}>
              Create agent
            </Button>
          </>
        )
      }
    >
      {created ? (
        <div className="space-y-3 text-sm">
          <p>
            Token for <strong>{created.agent.name}</strong>. <strong>It is shown only once.</strong> Copy it into the agent’s config now.
          </p>
          <CopyField value={created.token} label="Agent token" />
          <p className="text-xs text-slate-500">The agent appears online after its first heartbeat.</p>
        </div>
      ) : (
        <div className="space-y-4">
          <p className="text-sm text-slate-600">For a server outside the DigitalOcean fleet. You’ll get a one-time token for the agent to authenticate with.</p>
          <Field label="Name" hint="Letters, digits and dashes, e.g. hetzner-fsn-01">
            {(id) => <Input id={id} value={name} onChange={(e) => setName(e.target.value)} autoFocus />}
          </Field>
          <ErrorNote error={create.error} />
        </div>
      )}
    </Dialog>
  );
}
