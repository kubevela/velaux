import { assert, expect } from 'chai';

import {
  allHubsPath,
  hubBase,
  hubName,
  hubOwnPage,
  hubPath,
  hubPathFromAllHubs,
  isPortalRoot,
  menuAt,
  pageMode,
  setServerMode,
  switchHubPath,
  whenServerMode,
} from '../hubBase';

describe('hubBase', () => {
  it('is the hub prefix a portal serves the page under', () => {
    expect(hubBase('/hubs/eu-west/applications/shop')).to.equal('/hubs/eu-west');
    expect(hubBase('/hubs/eu-west')).to.equal('/hubs/eu-west');
    expect(hubBase('/hubs/eu-west/')).to.equal('/hubs/eu-west');
  });
  it('is empty when VelaUX is served on its own', () => {
    expect(hubBase('/applications/shop')).to.equal('');
    expect(hubBase('/')).to.equal('');
    expect(hubBase('/hubs')).to.equal('');
    expect(hubBase('/hubsx/eu/applications')).to.equal('');
  });
});

describe('hubPath', () => {
  it('puts a root path under the hub a portal serves the page under', () => {
    expect(hubPath('/public/plugins/x/img/logo.svg', '/hubs/eu/plugins/x')).to.equal(
      '/hubs/eu/public/plugins/x/img/logo.svg'
    );
  });
  it('leaves a path already under the hub, a full URL or a relative path alone', () => {
    expect(hubPath('/hubs/eu/public/a.svg', '/hubs/eu/plugins/x')).to.equal('/hubs/eu/public/a.svg');
    expect(hubPath('https://example.com/a.svg', '/hubs/eu/x')).to.equal('https://example.com/a.svg');
    expect(hubPath('//cdn.example.com/a.svg', '/hubs/eu/x')).to.equal('//cdn.example.com/a.svg');
    expect(hubPath('img/a.svg', '/hubs/eu/x')).to.equal('img/a.svg');
  });
  it('changes nothing when VelaUX is served on its own', () => {
    expect(hubPath('/public/plugins/x/img/logo.svg', '/plugins/x')).to.equal('/public/plugins/x/img/logo.svg');
  });
});

describe('switchHubPath', () => {
  it('opens the same section on the other hub, not the same object, which may not exist there', () => {
    expect(switchHubPath('/hubs/eu/applications/shop/envs/prod', 'us')).to.equal('/hubs/us/applications');
    expect(switchHubPath('/hubs/eu/clusters', 'us')).to.equal('/hubs/us/clusters');
  });
  it('opens the hub home from the hub home', () => {
    expect(switchHubPath('/hubs/eu', 'us')).to.equal('/hubs/us/');
    expect(switchHubPath('/hubs/eu/', 'us')).to.equal('/hubs/us/');
  });
});

describe('isPortalRoot', () => {
  it('is a portal page outside every hub', () => {
    expect(isPortalRoot('portal', '/')).to.equal(true);
    expect(isPortalRoot('portal', '/settings/hubs')).to.equal(true);
  });
  it('is not a hub page under a portal, nor any page of a hub on its own', () => {
    expect(isPortalRoot('portal', '/hubs/eu/applications')).to.equal(false);
    expect(isPortalRoot('hub', '/')).to.equal(false);
    expect(isPortalRoot(undefined, '/')).to.equal(false);
  });
});

describe('menuAt', () => {
  const hubMenu = {
    name: 'applications',
    workspace: 'continuous-delivery',
    to: '/applications',
    relatedRoute: ['^/applications'],
  };
  it('shows hub menus as they are on a hub', () => {
    expect(menuAt(hubMenu, false)).to.deep.equal(hubMenu);
    expect(menuAt({ ...hubMenu, allHubs: '/all/applications' }, false)?.to).to.equal('/applications');
  });
  it('opens a menu with an All Hubs page there at the portal root', () => {
    const shown = menuAt({ ...hubMenu, allHubs: '/all/applications', comingSoon: true }, true);
    expect(shown?.to).to.equal('/all/applications');
    expect(shown?.relatedRoute).to.deep.equal(['^/all/applications']);
    expect(shown?.comingSoon).to.equal(false);
    expect(shown?.permission).to.equal(undefined);
  });
  it('greys a sidebar menu with no All Hubs page at the portal root, so the sidebar matches a hub', () => {
    const shown = menuAt({ ...hubMenu, permission: { resource: 'x', action: 'list' } }, true);
    expect(shown?.comingSoon).to.equal(true);
    expect(shown?.onlyOnHubs).to.equal(true);
    expect(shown?.permission).to.equal(undefined);
  });
  it('leaves out admin menus with no All Hubs page at the portal root', () => {
    expect(menuAt({ ...hubMenu, workspace: 'admin' }, true)).to.equal(undefined);
  });
  it('shows portal menus only at the portal root, and shared ones in both', () => {
    expect(menuAt({ ...hubMenu, portal: 'only' }, true)?.to).to.equal('/applications');
    expect(menuAt({ ...hubMenu, portal: 'only' }, false)).to.equal(undefined);
    expect(menuAt({ ...hubMenu, workspace: 'admin', portal: 'also' }, true)?.to).to.equal('/applications');
    expect(menuAt({ ...hubMenu, workspace: 'admin', portal: 'also' }, false)?.to).to.equal('/applications');
  });
});

describe('whenServerMode', () => {
  it('waits for the server to say what it is', async () => {
    const waiting = whenServerMode();
    setServerMode('portal');
    expect(await waiting).to.equal('portal');
    expect(await whenServerMode()).to.equal('portal', 'and answers at once after');
  });
});

describe('allHubsPath and hubPathFromAllHubs', () => {
  it('opens the All Hubs page for the hub page you are on', () => {
    expect(allHubsPath('/hubs/eu/definitions/trait')).to.equal('/all/definitions');
    expect(allHubsPath('/hubs/eu/applications/shop/config')).to.equal('/all/applications');
    expect(allHubsPath('/hubs/eu/platform/projects')).to.equal('/all/projects');
    expect(allHubsPath('/hubs/eu/clusters')).to.equal('/all/clusters');
    expect(allHubsPath('/hubs/eu/addons/fluxcd')).to.equal('/all/addons');
  });
  it('opens the portal home from a hub page with no All Hubs page', () => {
    expect(allHubsPath('/hubs/eu/pipelines')).to.equal('/');
  });
  it('opens the hub page for the All Hubs page you are on', () => {
    expect(hubPathFromAllHubs('/all/definitions', 'us')).to.equal('/hubs/us/definitions');
    expect(hubPathFromAllHubs('/all/projects', 'us')).to.equal('/hubs/us/platform/projects');
    expect(hubPathFromAllHubs('/', 'us')).to.equal('/hubs/us/');
    expect(hubPathFromAllHubs('/settings/hubs', 'us')).to.equal('/hubs/us/');
  });
});

describe('pageMode', () => {
  const menus = [
    { workspace: 'continuous-delivery', to: '/', relatedRoute: ['^/$'], portal: 'only' as const },
    {
      workspace: 'continuous-delivery',
      to: '/settings/hubs',
      relatedRoute: ['^/settings/hubs'],
      portal: 'only' as const,
    },
    {
      workspace: 'continuous-delivery',
      to: '/applications',
      relatedRoute: ['^/applications'],
      allHubs: '/all/applications',
    },
    { workspace: 'admin', to: '/settings', relatedRoute: ['^/settings$'], portal: 'also' as const },
    { workspace: 'admin', to: '/settings/group-mappings', relatedRoute: ['^/settings/group-mappings$'] },
    { workspace: 'admin', to: '/permission-sets', relatedRoute: ['^/permission-sets$'] },
    { workspace: 'continuous-delivery', to: '', relatedRoute: [] },
  ];

  it('turns a hub page away at the portal root', () => {
    assert.equal(pageMode(menus, '/settings/group-mappings', true), 'hubs-only');
    assert.equal(pageMode(menus, '/permission-sets', true), 'hubs-only');
    assert.equal(pageMode(menus, '/applications/shop', true), 'hubs-only');
  });

  it('turns a portal page away on a hub', () => {
    assert.equal(pageMode(menus, '/settings/hubs', false), 'portal-only');
    assert.equal(pageMode(menus, '/settings/hubs/eu', false), 'portal-only');
  });

  it('lets a page through where it belongs', () => {
    assert.equal(pageMode(menus, '/settings/hubs', true), 'ok');
    assert.equal(pageMode(menus, '/settings', true), 'ok');
    assert.equal(pageMode(menus, '/settings', false), 'ok');
    assert.equal(pageMode(menus, '/settings/group-mappings', false), 'ok');
  });

  it("opens a menu's All Hubs page at the portal root, even where its hub route would match it", () => {
    const unanchored = [
      { workspace: 'continuous-delivery', to: '/applications', relatedRoute: ['/applications'], allHubs: '/all/applications' },
      { workspace: 'extension', to: '/definitions', relatedRoute: ['/definitions'], allHubs: '/all/definitions' },
    ];
    assert.equal(pageMode(unanchored, '/all/applications', true), 'ok');
    assert.equal(pageMode(unanchored, '/all/definitions', true), 'ok');
    assert.equal(pageMode(unanchored, '/applications', true), 'hubs-only');
  });

  it('lets home and pages no menu names through anywhere', () => {
    assert.equal(pageMode(menus, '/', false), 'ok');
    assert.equal(pageMode(menus, '/', true), 'ok');
    assert.equal(pageMode(menus, '/notFound', true), 'ok');
  });
});

describe('hubOwnPage', () => {
  it('is the same page on the hub itself, outside the portal', () => {
    expect(hubOwnPage('https://eu.example.com', '/hubs/eu/applications/shop/config')).to.equal(
      'https://eu.example.com/applications/shop/config'
    );
  });
  it('is the hub home for the hub base itself', () => {
    expect(hubOwnPage('https://eu.example.com/', '/hubs/eu')).to.equal('https://eu.example.com/');
  });
});

describe('hubName', () => {
  it('is the hub a page is served under, or empty on its own', () => {
    expect(hubName('/hubs/us%20east/applications')).to.equal('us east');
    expect(hubName('/applications')).to.equal('');
  });
});
