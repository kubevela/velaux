import React, { useEffect, useState } from 'react';
import { AiOutlineGlobal } from 'react-icons/ai';

import type { Hub } from '@velaux/data';
import { listHubs } from '../../api/hub';
import { ListTitle } from '../../components/ListTitle';
import { Chip, ResourceCard, ResourceGrid } from '../../components/ResourceCard';
import type { Tone } from '../../components/StatusBadge';
import { Translation } from '../../components/Translation';
import { labelPairs } from '../../utils/hubReads';
import { momentDate } from '../../utils/common';

const health = (h: Hub): { tone: Tone; badge: string; note?: string } => {
  if (!h.health) {
    return { tone: 'neutral', badge: 'Checking' };
  }
  if (h.health.reachable) {
    return { tone: 'healthy', badge: 'Reachable' };
  }
  const since = h.health.lastSeen ? `Unreachable since ${momentDate(h.health.lastSeen)}` : 'Never reached';
  return { tone: 'unhealthy', badge: 'Unreachable', note: since };
};

// knownVersion is false until a hub has reported the KubeVela it runs on.
const knownVersion = (h: Hub) => !!h.health?.kubeVelaVersion;

// PortalHubs is a portal's home: a card per hub it serves.
const PortalHubs = () => {
  const [hubs, setHubs] = useState<Hub[]>([]);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    listHubs()
      .then((res) => setHubs((res && res.hubs) || []))
      .finally(() => setLoaded(true));
  }, []);

  return (
    <div>
      <ListTitle
        title="Hubs"
        subTitle="The KubeVela control planes this Global Portal serves. Open one to work in it as yourself."
      />
      {loaded && hubs.length === 0 && (
        <div className="portal-hubs-empty">
          <Translation>No hubs yet. An admin adds them under Manage Hubs.</Translation>
        </div>
      )}
      <ResourceGrid>
        {hubs.map((h) => {
          const { tone, badge, note } = health(h);
          const open = () => window.location.assign(`/hubs/${h.name}/`);
          return (
            <ResourceCard
              key={h.name}
              tone={tone}
              badge={badge}
              icon={<AiOutlineGlobal size={28} />}
              title={h.alias || h.name}
              subtitle={h.alias ? h.name : undefined}
              onOpen={open}
              description={note || h.url}
              chips={
                <>
                  {labelPairs(h.labels).map((l) => (
                    <Chip key={l}>{l}</Chip>
                  ))}
                  {knownVersion(h) && <Chip tone="accent">KubeVela {h.health?.kubeVelaVersion}</Chip>}
                </>
              }
              footLeft={h.health?.checkedAt ? `Checked ${momentDate(h.health.checkedAt)}` : undefined}
              footRight={
                <span className="portal-hubs-links" style={{ display: 'inline-flex', gap: 16 }}>
                  <a href={`/all/clusters?hub=${encodeURIComponent(h.name)}`}>
                    <Translation>Clusters</Translation>
                  </a>
                  <a onClick={open}>
                    <Translation>Open</Translation> →
                  </a>
                </span>
              }
            />
          );
        })}
      </ResourceGrid>
    </div>
  );
};

export default PortalHubs;
