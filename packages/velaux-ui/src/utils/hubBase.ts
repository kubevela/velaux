const hubPrefix = /^\/hubs\/([^/]+)/;

/**
 * The prefix a portal serves one hub's pages, API and plugins under,
 * `/hubs/<hub>`, read from the address. Empty when VelaUX is served on its own.
 */
export function hubBase(pathname: string = window.location.pathname): string {
  const match = hubPrefix.exec(pathname);
  return match ? `/hubs/${match[1]}` : '';
}

/** hubName is the hub the page at pathname is served under, or empty when VelaUX is served on its own. */
export function hubName(pathname: string = window.location.pathname): string {
  const match = hubPrefix.exec(pathname);
  return match ? decodeURIComponent(match[1]) : '';
}

/** hubOwnPage is the page at pathname on the hub's own VelaUX at hubURL, outside the portal. */
export function hubOwnPage(hubURL: string, pathname: string = window.location.pathname): string {
  return hubURL.replace(/\/+$/, '') + (pathname.slice(hubBase(pathname).length) || '/');
}

/**
 * path under the hub the page is served under, for a root path the hub's own
 * server handed out (a plugin logo, say). Full URLs and relative paths are
 * left alone, as is a path already under the hub.
 */
export function hubPath(path: string, pathname: string = window.location.pathname): string {
  const base = hubBase(pathname);
  if (!base || !path.startsWith('/') || path.startsWith('//') || path === base || path.startsWith(base + '/')) {
    return path;
  }
  return base + path;
}

/**
 * The page to open on hub `to` from `pathname` on another hub: the same
 * section, not the same object, which that hub may not have.
 */
export function switchHubPath(pathname: string, to: string): string {
  const base = hubBase(pathname);
  const section = pathname.slice(base.length).split('/').filter(Boolean)[0];
  return `/hubs/${to}/${section || ''}`;
}

// allHubsPages pairs each All Hubs page with the hub page it gathers.
const allHubsPages: Array<[string, string]> = [
  ['/all/applications', '/applications'],
  ['/all/projects', '/platform/projects'],
  ['/all/clusters', '/clusters'],
  ['/all/definitions', '/definitions'],
  ['/all/addons', '/addons'],
];

const under = (path: string, prefix: string) => path === prefix || path.startsWith(prefix + '/');

/** allHubsPath is the All Hubs page for the hub page at pathname, or the portal home. */
export function allHubsPath(pathname: string): string {
  const path = pathname.slice(hubBase(pathname).length);
  const page = allHubsPages.find(([, hub]) => under(path, hub));
  return page ? page[0] : '/';
}

/** hubPathFromAllHubs is hub `to`'s page for the All Hubs page at pathname, or its home. */
export function hubPathFromAllHubs(pathname: string, to: string): string {
  const page = allHubsPages.find(([all]) => under(pathname, all));
  return `/hubs/${to}${page ? page[1] : '/'}`;
}

/** Where a menu shows when VelaUX is a portal: only at its root, or there as well as on hubs. */
export type PortalMenu = 'only' | 'also';

let serverMode: string | undefined;
let modeKnown: (mode?: string) => void;
const serverModeKnown = new Promise<string | undefined>((resolve) => (modeKnown = resolve));

/** setServerMode records what the server that served the page is: hub or portal. */
export function setServerMode(mode?: string) {
  serverMode = mode;
  modeKnown(mode);
}

/** whenServerMode resolves once the server has said what it is. */
export function whenServerMode(): Promise<string | undefined> {
  return serverModeKnown;
}

/** isPortalRoot is a portal's own page, outside every hub. */
export function isPortalRoot(
  mode: string | undefined = serverMode,
  pathname: string = window.location.pathname
): boolean {
  return mode === 'portal' && hubBase(pathname) === '';
}

type MenuLike = {
  workspace: string;
  to: string;
  relatedRoute: Array<string | RegExp> | any[];
  portal?: PortalMenu;
  allHubs?: string;
  comingSoon?: boolean;
  onlyOnHubs?: boolean;
  permission?: unknown;
};

/** PageMode is whether a page belongs where it was opened, or only on hubs or the portal. */
export type PageMode = 'ok' | 'hubs-only' | 'portal-only';

/**
 * pageMode is whether the page at path, relative to any hub base, belongs
 * where it was opened, judged by the menus that name it: a hub's page at a
 * portal's root, or a portal's page anywhere else, would call APIs that
 * server does not have. Home, and a page no menu names, belong everywhere; a
 * menu's All Hubs page belongs at a portal's root.
 */
export function pageMode(menus: MenuLike[], path: string, portalRoot: boolean): PageMode {
  if (path === '/') {
    return 'ok';
  }
  if (portalRoot && menus.some((m) => m.allHubs && (path === m.allHubs || path.startsWith(m.allHubs + '/')))) {
    return 'ok';
  }
  const naming = menus.filter((m) => (m.relatedRoute || []).some((r: string | RegExp) => !!path.match(r)));
  if (naming.length === 0) {
    return 'ok';
  }
  if (portalRoot) {
    return naming.some((m) => m.portal) ? 'ok' : 'hubs-only';
  }
  return naming.some((m) => m.portal !== 'only') ? 'ok' : 'portal-only';
}

/**
 * menuAt is a menu as it shows at a portal's root or anywhere else, or
 * undefined where it does not show. At the root the sidebar keeps a hub's
 * sections: a menu with an All Hubs page opens it, and one without is greyed.
 * Each hub decides what its own pages allow, so neither is checked here.
 */
export function menuAt<T extends MenuLike>(menu: T, portalRoot: boolean): T | undefined {
  if (!portalRoot) {
    return menu.portal === 'only' ? undefined : menu;
  }
  if (menu.portal) {
    return menu;
  }
  if (menu.allHubs) {
    return { ...menu, to: menu.allHubs, relatedRoute: [`^${menu.allHubs}`], comingSoon: false, permission: undefined };
  }
  if (menu.workspace === 'admin') {
    return undefined;
  }
  return { ...menu, comingSoon: true, onlyOnHubs: true, permission: undefined };
}
