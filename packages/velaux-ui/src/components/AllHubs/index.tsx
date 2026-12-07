import { Input, Message, Select } from '@alifd/next';
import React, { useEffect, useState } from 'react';
import { AiOutlineGlobal, AiOutlineReload, AiOutlineSearch } from 'react-icons/ai';

import type { HubPart } from '@velaux/data';
import { getHubSettings } from '../../api/hub';
import i18n from '../../i18n';
import { ageText, groupHubs, labelPairs, oldestRead, shownCount } from '../../utils/hubReads';
import { locale } from '../../utils/locale';
import { RowAction } from '../RowAction';
import '../../pages/ApplicationList/components/SelectSearch/index.less';
import './index.less';

// HubRef is the hub an item is listed from, in a portal's All Hubs pages.
export type HubRef = {
  name: string;
  label: string;
  labels?: Record<string, string>;
  // group is the hub's value of the label the portal groups hubs by.
  group?: string;
  kubeVelaVersion?: string;
  // envClusters is each env an application runs in, with the clusters behind it.
  envClusters?: Record<string, string[]>;
};

export const hubRefOf = (h: HubPart, groupBy = ''): HubRef => ({
  name: h.name,
  label: h.alias || h.name,
  labels: h.labels,
  group: (groupBy && h.labels?.[groupBy]) || undefined,
  kubeVelaVersion: h.kubeVelaVersion,
});

// useHubGroupBy is the label key the portal groups hubs by, once read.
export function useHubGroupBy() {
  const [groupBy, setGroupBy] = useState('');
  useEffect(() => {
    getHubSettings().then((s) => setGroupBy(s.groupBy));
  }, []);
  return groupBy;
}

// hubHref is a path on a hub's own pages, under the portal.
export const hubHref = (hub: string, path: string) => `/hubs/${hub}${path}`;

// HubBadge names the hub an item is on, with its value of the label hubs are
// grouped by; its labels and KubeVela show on hover.
export const HubBadge = ({ hub, extra }: { hub?: HubRef; extra?: React.ReactNode }) =>
  hub ? (
    <span className="app-hub" title={hubTitle(hub)}>
      <AiOutlineGlobal className="app-hub-icon" />
      <span className="app-hub-text">
        <span className="app-hub-name">{hub.label}</span>
        {hub.group && <span className="app-hub-region">{hub.group}</span>}
      </span>
      {extra && <span className="app-hub-extra">{extra}</span>}
    </span>
  ) : null;

// hubTitle is a hub's name, labels and KubeVela, for a hover.
const hubTitle = (h: HubRef) =>
  [h.name, ...labelPairs(h.labels), h.kubeVelaVersion && `KubeVela ${h.kubeVelaVersion}`].filter(Boolean).join('\n');

// hubText is what a search over hubs matches: name, alias and labels.
export const hubText = (
  h: { name: string; alias?: string; labels?: Record<string, string> },
  ...more: Array<string | undefined>
) => [h.alias, h.name, ...labelPairs(h.labels), ...more].filter(Boolean).join(' ');

// HubWarnings names each hub that could not be read in full, and why.
// Hubs that fail the same way share a line, so many failures stay one message.
export const HubWarnings = ({ hubs }: { hubs: HubPart[] }) => {
  const failed = hubs.filter((h) => h.error);
  if (failed.length === 0) {
    return null;
  }
  const byError = new Map<string, HubPart[]>();
  failed.forEach((h) => byError.set(h.error!, [...(byError.get(h.error!) || []), h]));
  return (
    <Message
      type="warning"
      className="all-hubs-warning"
      title={`${failed.length} of ${hubs.length} hubs could not be read in full; the rest are shown`}
    >
      {Array.from(byError.entries()).map(([error, hs]) => (
        <div key={error} className="all-hubs-warning-line">
          <span className="all-hubs-warning-error">{error}:</span>
          <HubList hubs={hs.map((h) => hubRefOf(h))} />
        </div>
      ))}
    </Message>
  );
};

// HubProgress is how far a read across hubs has got.
export type HubProgress = { total: number; done: number; failed: number };

// HubReadProgress shows how many hubs have answered while a read across hubs runs.
// Once it is done, it says how old the oldest hub answer shown is, if that is
// worth saying: the portal serves recent answers while it reads hubs again.
export const HubReadProgress = ({ progress, hubs }: { progress: HubProgress; hubs?: HubPart[] }) => {
  if (progress.total === 0 || progress.done >= progress.total) {
    const oldest = hubs && oldestRead(hubs);
    const age = oldest ? ageText(Date.now() - oldest) : '';
    return age ? (
      <div className="all-hubs-age">
        {i18n.t('Hub data as of').toString()} {age}. {i18n.t('Refresh reads every hub live.').toString()}
      </div>
    ) : null;
  }
  return (
    <div
      className="all-hubs-progress"
      role="progressbar"
      aria-valuemin={0}
      aria-valuemax={progress.total}
      aria-valuenow={progress.done}
    >
      <div className="all-hubs-progress-bar">
        <div style={{ width: `${(100 * progress.done) / progress.total}%` }} />
      </div>
      <span>
        {i18n.t('Reading hubs').toString()} {progress.done} / {progress.total}
        {progress.failed > 0 && <span className="all-hubs-progress-failed"> ({progress.failed} failed)</span>}
      </span>
    </div>
  );
};

// HubList names hubs as links, up to max, with the rest behind "+N more".
export const HubList = (props: {
  hubs: HubRef[];
  href?: (h: HubRef) => string;
  extra?: (h: HubRef) => React.ReactNode;
  max?: number;
  className?: string;
}) => {
  const [open, setOpen] = useState(false);
  const n = shownCount(props.hubs.length, props.max || 5, open);
  return (
    <span className={`all-hubs-list ${props.className || ''}`}>
      {props.hubs.slice(0, n).map((h) => {
        const body = (
          <>
            {h.label}
            {props.extra && props.extra(h)}
          </>
        );
        return props.href ? (
          <a key={h.name} className="all-hubs-list-item" href={props.href(h)} title={hubTitle(h)}>
            {body}
          </a>
        ) : (
          <span key={h.name} className="all-hubs-list-item" title={hubTitle(h)}>
            {body}
          </span>
        );
      })}
      {props.hubs.length > n && (
        <a className="all-hubs-list-more" onClick={() => setOpen(true)}>
          +{props.hubs.length - n} more
        </a>
      )}
      {open && props.hubs.length > (props.max || 5) + 1 && (
        <a className="all-hubs-list-more" onClick={() => setOpen(false)}>
          {i18n.t('Show fewer').toString()}
        </a>
      )}
    </span>
  );
};

// HubOption is a hub as a Select option; text is what a search matches.
export type HubOption = { label: React.ReactNode; value: string; text: string };

// matches is whether an option's text holds the search.
export const matches = (o: { text: string }, search: string) =>
  o.text.toLowerCase().includes(search.trim().toLowerCase());

// hubOptions is the hubs matching search as Select options, grouped by the
// label groupBy names once that makes more than one group.
export const hubOptions = <H extends { name: string; alias?: string; labels?: Record<string, string> }>(
  hubs: H[],
  option: (h: H) => HubOption,
  search = '',
  groupBy = ''
) => {
  const groups = groupHubs(
    hubs.filter((h) => matches(option(h), search)),
    groupBy
  );
  if (groups.length < 2) {
    return groups.flatMap((g) => g.hubs.map(option));
  }
  return groups.map((g) => ({
    label: g.value || i18n.t('No {{key}}', { key: groupBy }).toString(),
    children: g.hubs.map(option),
  }));
};

// useHubSearch is a hub Select's search: hubOptions filters by it, so a
// region with no match drops out with its hubs.
export function useHubSearch() {
  const [search, setSearch] = useState('');
  return {
    search,
    selectProps: {
      showSearch: true,
      filterLocal: false,
      onSearch: setSearch,
      onVisibleChange: (visible: boolean) => !visible && setSearch(''),
    },
  };
}

// HubLabelSelect filters by hub labels: each key=value any hub holds.
export const HubLabelSelect = (props: {
  hubs: Array<{ labels?: Record<string, string> }>;
  value: string[];
  onChange: (v: string[]) => void;
}) => {
  const pairs = Array.from(new Set(props.hubs.flatMap((h) => labelPairs(h.labels)))).sort();
  if (pairs.length === 0) {
    return null;
  }
  return (
    <Select
      locale={locale().Select}
      hasClear
      showSearch
      mode="multiple"
      label={i18n.t('Hub labels').toString()}
      placeholder={i18n.t('All').toString()}
      value={props.value}
      onChange={(v: string[]) => props.onChange(v || [])}
      dataSource={pairs.map((p) => ({ label: p, value: p }))}
      className="app-filter-bar-select labels"
    />
  );
};

// HubFilterBar is the hub pages' filter bar: a search, a hub filter, and any
// filters of the page's own.
export const HubFilterBar = (props: {
  hubs: HubPart[];
  hub?: string;
  setHub: (hub?: string) => void;
  hubLabels: string[];
  setHubLabels: (v: string[]) => void;
  query: string;
  setQuery: (q: string) => void;
  placeholder?: string;
  onRefresh: () => void;
  children?: React.ReactNode;
}) => {
  const hubSearch = useHubSearch();
  const groupBy = useHubGroupBy();
  return (
    <div className="app-filter-bar all-hubs-filter">
      <Input
        innerBefore={<AiOutlineSearch className="app-filter-bar-search-icon" />}
        hasClear
        placeholder={i18n.t(props.placeholder || 'Search by name or description').toString()}
        onChange={(v: string) => props.setQuery(v)}
        value={props.query}
        className="app-filter-bar-search"
      />
      <Select
        locale={locale().Select}
        mode="single"
        label={i18n.t('Hub').toString()}
        placeholder={i18n.t('All').toString()}
        onChange={(v: string) => props.setHub(v || undefined)}
        {...hubSearch.selectProps}
        dataSource={hubOptions(
          props.hubs,
          (h) => ({
            label: h.readAt ? `${h.alias || h.name} (${h.count})` : h.alias || h.name,
            value: h.name,
            text: hubText(h),
          }),
          hubSearch.search,
          groupBy
        )}
        className="app-filter-bar-select all-hubs-hub-filter"
        hasClear
        value={props.hub}
      />
      <HubLabelSelect hubs={props.hubs} value={props.hubLabels} onChange={props.setHubLabels} />
      {props.children}
      <div className="app-filter-bar-actions">
        <RowAction icon={<AiOutlineReload />} label="Refresh" onClick={props.onRefresh} />
      </div>
    </div>
  );
};
