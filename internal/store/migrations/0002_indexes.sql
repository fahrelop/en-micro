-- Counter queries sum blocks per campaign.
CREATE INDEX blocks_campaign ON blocks (campaign_id, state);
-- Retention deletes results of old campaigns.
CREATE INDEX campaigns_finished ON campaigns (finished_at) WHERE finished_at IS NOT NULL;
