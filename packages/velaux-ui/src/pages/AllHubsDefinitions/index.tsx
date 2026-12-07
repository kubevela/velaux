import { Button, Dialog, Loading, Select, Table } from '@alifd/next';
import * as yaml from 'js-yaml';
import React, { useState } from 'react';

import type { DefinitionBase } from '@velaux/data';
import type { HubGroupRow } from '../../components/AllHubs/paged';
import { HubPageMore, hubVersionSpec, usePagedHubGroups } from '../../components/AllHubs/paged';
import { hasLabels } from '../../utils/hubReads';
import { HubFilterBar, HubList, hubRefOf, HubWarnings, hubHref, HubReadProgress } from '../../components/AllHubs';
import { ListTitle } from '../../components/ListTitle';
import { StatusBadge } from '../../components/StatusBadge';
import { Translation } from '../../components/Translation';
import i18n from '../../i18n';
import { locale } from '../../utils/locale';
import './index.less';

type DefinitionType = 'component' | 'trait' | 'policy' | 'workflowstep';

const types: Array<{ label: string; value: DefinitionType }> = [
  { label: 'Component', value: 'component' },
  { label: 'Trait', value: 'trait' },
  { label: 'Policy', value: 'policy' },
  { label: 'Workflow Step', value: 'workflowstep' },
];

type Row = HubGroupRow<DefinitionBase>;

// readable is value with tabs in its text as spaces, so templates print as
// blocks of lines rather than one escaped string.
const readable = (value: unknown): unknown => {
  if (typeof value === 'string') {
    return value.replace(/\t/g, '    ');
  }
  if (Array.isArray(value)) {
    return value.map(readable);
  }
  if (value && typeof value === 'object') {
    return Object.fromEntries(Object.entries(value as Record<string, unknown>).map(([k, v]) => [k, readable(v)]));
  }
  return value;
};

// shownSpec is a version's spec, shown on demand.
type ShownSpec = { name: string; id: string; spec?: unknown; hubs?: string[] };

// AllHubsDefinitions is each definition once, with the hubs that have it and
// whether they hold the same one.
const AllHubsDefinitions = () => {
  const [type, setType] = useState<DefinitionType>('component');
  const {
    hubs,
    shown,
    options,
    progress,
    loading,
    loadingMore,
    more,
    page,
    reload,
    hub,
    setHub,
    hubLabels,
    setHubLabels,
    query,
    setQuery,
  } = usePagedHubGroups<DefinitionBase>('definitions', type);
  const rows = shown;
  const [shownSpec, setShownSpec] = useState<ShownSpec>();
  const showSpec = (name: string, id: string) => {
    setShownSpec({ name, id });
    hubVersionSpec('definitions', name, id, { type, hub, hubLabels: hubLabels.join(',') || undefined }).then(
      (res) => res && setShownSpec({ name, id, spec: res.spec, hubs: res.hubs })
    );
  };
  // inScope is the hubs read, and answered, that the hub label filter keeps.
  const inScope = hubs.filter((h) => !h.error && !h.pending && hasLabels(h, hubLabels));
  const reachable = inScope.length;

  // missingFrom names the hubs read that do not have the definition.
  const missingFrom = (r: Row) => inScope.filter((h) => !r.on.some((o) => o.name === h.name));

  // versions lists each version of a definition, the hubs that hold it, and
  // where each differs from the first, which most hubs hold.
  const versions = (r: Row) => {
    const missing = hub ? [] : missingFrom(r);
    return (
      <div className="definition-versions-panel">
        <table className="definition-versions">
          <thead>
            <tr>
              <th>
                <Translation>Version</Translation>
              </th>
              <th>
                <Translation>Hubs</Translation>
              </th>
              <th>{r.versions.length > 1 && <Translation>Differs from version 1 in</Translation>}</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {r.versions.map((v, i) => (
              <tr key={v.id}>
                <td className="definition-version">
                  <span className={`definition-version-dot v${Math.min(i, 3)}`} />
                  {i + 1}
                  <code>{v.id}</code>
                </td>
                <td>
                  <HubList
                    hubs={v.hubs}
                    href={(h) => hubHref(h.name, `/definitions/${type}/${r.name}/doc`)}
                    extra={(h) =>
                      h.kubeVelaVersion && <span className="definition-hub-version">({h.kubeVelaVersion})</span>
                    }
                  />
                </td>
                <td>
                  {v.differs.map((path) => (
                    <code key={path} className="definition-path">
                      {path}
                    </code>
                  ))}
                </td>
                <td>
                  <Button text type="primary" onClick={() => showSpec(r.name, v.id)}>
                    <Translation>View spec</Translation>
                  </Button>
                </td>
              </tr>
            ))}
            {missing.length > 0 && (
              <tr className="definition-missing">
                <td className="definition-version">
                  <Translation>Missing</Translation>
                </td>
                <td colSpan={3}>
                  <HubList className="definition-missing-hubs" hubs={missing.map((h) => hubRefOf(h))} />
                </td>
              </tr>
            )}
          </tbody>
        </table>
      </div>
    );
  };

  const { Column } = Table;
  return (
    <div>
      <ListTitle
        title="Definitions"
        subTitle="Each definition once, and whether every hub holds the same one. Open a row for its versions across hubs."
      />
      <HubWarnings hubs={hubs} />
      <HubFilterBar
        hubs={options}
        hub={hub}
        setHub={setHub}
        query={query}
        setQuery={setQuery}
        hubLabels={hubLabels}
        setHubLabels={setHubLabels}
        onRefresh={reload}
      >
        <Select
          locale={locale().Select}
          label={i18n.t('Type').toString()}
          value={type}
          onChange={(v: DefinitionType) => setType(v)}
          dataSource={types.map((t) => ({ label: i18n.t(t.label).toString(), value: t.value }))}
          className="app-filter-bar-select"
        />
      </HubFilterBar>
      <HubReadProgress progress={progress} hubs={hubs} />
      <Loading visible={loading} style={{ width: '100%' }}>
        <Table
          locale={locale().Table}
          className="customTable all-hubs-definitions"
          dataSource={rows}
          primaryKey="name"
          expandedRowRender={versions}
          expandedRowIndent={[1, 0]}
        >
          <Column
            title={<Translation>Name</Translation>}
            dataIndex="name"
            width={240}
            cell={(v: string, i: number, r: Row) => (
              <div>
                <span className="definition-name">{v}</span>
                {r.item.ownerAddon && <span className="definition-addon">{r.item.ownerAddon}</span>}
              </div>
            )}
          />
          <Column
            title={<Translation>Description</Translation>}
            dataIndex="item"
            cell={(v: DefinitionBase) => v.description}
          />
          <Column
            title={<Translation>Across hubs</Translation>}
            dataIndex="versions"
            width={220}
            cell={(v: Row['versions'], i: number, r: Row) => {
              if (v.length > 1) {
                return <StatusBadge tone="unhealthy" label={`${v.length} versions`} />;
              }
              if (!hub && r.on.length < reachable) {
                return <StatusBadge tone="suspended" label={`On ${r.on.length} of ${reachable} hubs`} />;
              }
              return <StatusBadge tone="healthy" label="Same everywhere" />;
            }}
          />
        </Table>
      </Loading>
      <HubPageMore
        shown={rows.length}
        page={page}
        loading={loadingMore}
        onMore={more}
        noun={i18n.t('definitions').toString()}
      />
      {shownSpec && (
        <Dialog
          v2
          visible
          width={880}
          title={`${shownSpec.name} @ ${shownSpec.id}`}
          footer={false}
          onClose={() => setShownSpec(undefined)}
          locale={locale().Dialog}
        >
          <Loading visible={!shownSpec.spec} style={{ width: '100%' }}>
            {shownSpec.hubs && (
              <div className="definition-spec-hubs">
                <Translation>Held by</Translation> {shownSpec.hubs.join(', ')}
              </div>
            )}
            <pre className="definition-spec">
              {shownSpec.spec ? yaml.dump(readable(shownSpec.spec), { lineWidth: -1, noRefs: true }) : ''}
            </pre>
          </Loading>
        </Dialog>
      )}
    </div>
  );
};

export default AllHubsDefinitions;
