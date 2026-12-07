import { Button } from '@alifd/next';
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import type { AllHubsListResponse, HubPageInfo, HubPart, HubVersionSpec } from '@velaux/data';
import { listHubs } from '../../api/hub';
import { get } from '../../api/request';
import i18n from '../../i18n';
import type { HubProgress, HubRef } from '.';
import { hubRefOf, useHubGroupBy } from '.';

// hubPageSize is how many items, or names, a page across hubs asks for.
export const hubPageSize = 50;

// maxHubPage is the most the portal gives in one page.
const maxHubPage = 500;

// pendingRetryEvery is how soon a page asks again while a hub is still being read.
const pendingRetryEvery = 2 * 1000;

// refreshEvery is how often an open page takes the portal's latest answers.
const refreshEvery = 30 * 1000;

type Paged = { hubs: HubPart[]; page?: HubPageInfo };

// useDebounced is value once it has stopped changing for ms.
export function useDebounced<T>(value: T, ms = 300): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return v;
}

// useHubPages reads a list across hubs a page at a time, filtered by the
// Global Portal with params. more adds the next page; an open page refreshes
// what it shows every refreshEvery, and sooner while a hub is still being read.
export function useHubPages<R extends Paged, X>(
  path: string,
  params: Record<string, string | undefined>,
  rowsOf: (r: R) => X[]
) {
  const [rows, setRows] = useState<X[]>([]);
  const [hubs, setHubs] = useState<HubPart[]>([]);
  const [page, setPage] = useState<HubPageInfo>();
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  // run is the latest read; answers from an earlier one are dropped.
  const run = useRef(0);
  // shown is how many rows are on screen, so a refresh keeps them all.
  const shown = useRef(0);
  const key = JSON.stringify(params);

  const read = useCallback(
    (extra: Record<string, string | undefined>) =>
      get(path, { params: { ...params, ...extra }, customError: true }) as Promise<R | undefined>,
    // params is fixed for a key.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [path, key]
  );

  const load = useCallback(
    (limit: number, fresh: boolean, quiet: boolean) => {
      const id = ++run.current;
      if (!quiet) {
        setLoading(true);
      }
      read({ limit: String(limit), fresh: fresh ? 'true' : undefined })
        .then((res) => {
          if (id !== run.current || !res) {
            return;
          }
          const got = rowsOf(res);
          shown.current = got.length;
          setRows(got);
          setHubs(res.hubs || []);
          setPage(res.page);
        })
        .finally(() => id === run.current && setLoading(false));
    },
    // rowsOf is a pure function of the response, fixed per page.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [read]
  );

  const keep = () => Math.min(maxHubPage, Math.max(hubPageSize, shown.current));

  useEffect(() => {
    shown.current = 0;
    load(hubPageSize, false, false);
  }, [load]);

  const anyPending = hubs.some((h) => h.pending);
  useEffect(() => {
    const t = setTimeout(
      () => document.visibilityState === 'visible' && load(keep(), false, true),
      anyPending ? pendingRetryEvery : refreshEvery
    );
    return () => clearTimeout(t);
    // A new answer starts the wait again.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [load, anyPending, hubs]);

  const more = () => {
    if (!page?.next || loadingMore) {
      return;
    }
    const id = run.current;
    setLoadingMore(true);
    read({ limit: String(hubPageSize), cursor: page.next })
      .then((res) => {
        if (id !== run.current || !res) {
          return;
        }
        setRows((prev) => {
          const next = [...prev, ...rowsOf(res)];
          shown.current = next.length;
          return next;
        });
        setHubs(res.hubs || []);
        setPage(res.page);
      })
      .finally(() => setLoadingMore(false));
  };

  const progress: HubProgress = useMemo(
    () => ({
      total: hubs.length,
      done: hubs.filter((h) => !h.pending).length,
      failed: hubs.filter((h) => h.error).length,
    }),
    [hubs]
  );

  return { rows, hubs, page, progress, loading, loadingMore, more, reload: () => load(keep(), true, false) };
}

// useHubDirectory is every hub the portal serves, for the hub filters, with
// the counts the latest page gave where it has them.
export function useHubDirectory(answered: HubPart[]): HubPart[] {
  const [all, setAll] = useState<HubPart[]>([]);
  useEffect(() => {
    listHubs().then((res) =>
      setAll(((res && res.hubs) || []).filter((h) => !h.closed).map((h) => ({ ...h, count: 0 })))
    );
  }, []);
  return useMemo(() => {
    const got = new Map(answered.map((h) => [h.name, h]));
    return all.map((h) => got.get(h.name) || h);
  }, [all, answered]);
}

// useHubFilters is the hub, hub labels and search a page across hubs is
// filtered by, as the portal's query parameters.
function useHubFilters() {
  // A link may name the hub to show, as ?hub=<name>.
  const [hub, setHub] = useState<string | undefined>(
    () => new URLSearchParams(window.location.search).get('hub') || undefined
  );
  const [hubLabels, setHubLabels] = useState<string[]>([]);
  const [query, setQuery] = useState('');
  const q = useDebounced(query);
  const params = {
    hub,
    hubLabels: hubLabels.join(',') || undefined,
    q: q.trim() || undefined,
  };
  return { params, hub, setHub, hubLabels, setHubLabels, query, setQuery };
}

// usePagedAllHubs reads projects or clusters across hubs a page at a time,
// each item with its hub, filtered on the portal by hub, hub labels and a search.
export function usePagedAllHubs<T>(resource: 'projects' | 'clusters') {
  const groupBy = useHubGroupBy();
  const { params, ...filters } = useHubFilters();
  const paged = useHubPages<AllHubsListResponse<T>, { hub: string; item: T }>(`/api/v1/all/${resource}`, params, (r) =>
    (r.items || []).map((i) => ({ hub: i.hub, item: i.item }))
  );
  const shown = useMemo(() => {
    const refs = new Map(paged.hubs.map((h) => [h.name, hubRefOf(h, groupBy)]));
    return paged.rows.map((r): { hub: HubRef; item: T } => ({
      hub: refs.get(r.hub) || { name: r.hub, label: r.hub },
      item: r.item,
    }));
  }, [paged.rows, paged.hubs, groupBy]);
  const options = useHubDirectory(paged.hubs);
  return { ...paged, shown, options, ...filters };
}

/** HubGroupRow is one name across hubs: its item, the hubs holding it, and each version. */
export type HubGroupRow<T> = {
  name: string;
  item: T;
  on: HubRef[];
  versions: Array<{ id: string; hubs: HubRef[]; differs: string[] }>;
};

// usePagedHubGroups reads definitions or addons across hubs a page of names
// at a time, each name once with the versions hubs hold, grouped by the
// portal; type is the definition type.
export function usePagedHubGroups<T>(resource: 'definitions' | 'addons', type?: string) {
  const groupBy = useHubGroupBy();
  const { params, ...filters } = useHubFilters();
  const paged = useHubPages<AllHubsListResponse<T>, NonNullable<AllHubsListResponse<T>['groups']>[number]>(
    `/api/v1/all/${resource}`,
    { ...params, type, group: 'name' },
    (r) => r.groups || []
  );
  const shown = useMemo(() => {
    const refs = new Map(paged.hubs.map((h) => [h.name, hubRefOf(h, groupBy)]));
    const ref = (name: string): HubRef => refs.get(name) || { name, label: name };
    return paged.rows.map((g): HubGroupRow<T> => ({
      name: g.name,
      item: g.item,
      on: g.versions.flatMap((v) => v.hubs.map(ref)),
      versions: g.versions.map((v) => ({ id: v.id, hubs: v.hubs.map(ref), differs: v.differs || [] })),
    }));
  }, [paged.rows, paged.hubs, groupBy]);
  const options = useHubDirectory(paged.hubs);
  return { ...paged, shown, options, ...filters };
}

// hubVersionSpec is what one version of a definition or addon holds, read from the hubs holding it.
export function hubVersionSpec(
  resource: 'definitions' | 'addons',
  name: string,
  id: string,
  params: { type?: string; hub?: string; hubLabels?: string }
): Promise<HubVersionSpec | undefined> {
  return get(`/api/v1/all/${resource}/${encodeURIComponent(name)}/versions/${encodeURIComponent(id)}`, { params });
}

// HubPageMore says how much of a list across hubs is shown, and adds the next page.
export const HubPageMore = (props: {
  shown: number;
  page?: HubPageInfo;
  loading: boolean;
  onMore: () => void;
  noun?: string;
}) => {
  if (!props.page || props.page.total === 0) {
    return null;
  }
  return (
    <div className="all-hubs-more">
      <span>
        {i18n.t('Showing').toString()} {Math.min(props.shown, props.page.total)} {i18n.t('of').toString()}{' '}
        {props.page.total} {props.noun || ''}
      </span>
      {props.page.next && (
        <Button onClick={props.onMore} loading={props.loading}>
          {i18n.t('Show more').toString()}
        </Button>
      )}
    </div>
  );
};
