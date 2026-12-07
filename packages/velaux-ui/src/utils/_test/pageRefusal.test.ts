import { expect } from 'chai';

import { hubRefused, noteRefusedRead, onHubRefused, pageRefusal, resetHubRefusal } from '../pageRefusal';

const menus = [
  {
    workspace: 'continuous-delivery',
    name: 'Applications',
    label: 'Applications',
    to: '/applications',
    relatedRoute: ['/applications'],
    permission: { resource: 'project:?/application:*', action: 'list' },
  },
  { workspace: 'extension', name: 'Docs', label: 'Docs', to: '/docs', relatedRoute: ['/docs'] },
];

const reader = {
  name: 'aoife',
  platformPermissions: [],
  projectPermissions: {
    shop: [
      { name: 'app-view', resources: ['project:shop/application:*'], actions: ['list', 'detail'], effect: 'Allow' },
    ],
  },
} as any;
const stranger = { name: 'cian', platformPermissions: [], projectPermissions: {} } as any;

describe('pageRefusal', () => {
  beforeEach(() => resetHubRefusal());

  it('is nothing for a page the user may read', () => {
    expect(pageRefusal(menus, '/applications', reader)).to.equal(undefined);
    expect(pageRefusal(menus, '/applications/cart/config', reader)).to.equal(undefined);
  });

  it('refuses a page whose menu names a read the user lacks', () => {
    expect(pageRefusal(menus, '/applications', stranger)).to.deep.equal({ kind: 'page', label: 'Applications' });
  });

  it('is nothing for a page that names no read, or before the user is known', () => {
    expect(pageRefusal(menus, '/docs', stranger)).to.equal(undefined);
    expect(pageRefusal(menus, '/somewhere-else', stranger)).to.equal(undefined);
    expect(pageRefusal(menus, '/applications', {} as any)).to.equal(undefined);
    expect(pageRefusal(menus, '/applications', undefined)).to.equal(undefined);
  });

  it("refuses every page with the hub's message once the hub refuses who is signed in", () => {
    noteRefusedRead('/api/v1/auth/user_info', 403, {
      BusinessCode: 12020,
      Message: 'EU West takes only members of one of these groups: authors',
    });
    expect(hubRefused()).to.equal(true);
    expect(pageRefusal(menus, '/docs', undefined)).to.deep.equal({
      kind: 'hub',
      message: 'EU West takes only members of one of these groups: authors',
    });
  });

  it("takes the hub's refusal of who is signed in from whichever read meets it first", () => {
    noteRefusedRead('/api/v1/customisation', 403, {
      BusinessCode: 26025,
      Message: 'EU West takes only members of one of these groups: authors',
    });
    expect(pageRefusal(menus, '/applications', undefined)).to.deep.equal({
      kind: 'hub',
      message: 'EU West takes only members of one of these groups: authors',
    });
  });

  it('tells its listeners once, however many reads the hub refuses', () => {
    let told = 0;
    const off = onHubRefused(() => told++);
    noteRefusedRead('/api/v1/auth/user_info', 403, { BusinessCode: 26025, Message: 'refused' });
    noteRefusedRead('/api/v1/system_info', 403, { BusinessCode: 26025, Message: 'refused' });
    off();
    expect(told).to.equal(1);
  });

  it('leaves other refusals to their toasts', () => {
    noteRefusedRead('/api/v1/applications', 403, { BusinessCode: 12001, Message: 'no permission' });
    noteRefusedRead('/api/v1/auth/user_info', 401, { BusinessCode: 12002, Message: 'token expired' });
    expect(hubRefused()).to.equal(false);
    expect(pageRefusal(menus, '/docs', reader)).to.equal(undefined);
  });
});
