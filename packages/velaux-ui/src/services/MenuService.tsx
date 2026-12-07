import { Project, ApplicationBase, EnvBinding, Menu, MenuTypes, Workspace, LoginUserInfo } from '@velaux/data';
import * as React from 'react';
import _ from 'lodash';
import { FaLayerGroup } from 'react-icons/fa';
import {
  AiFillCodeSandboxCircle,
  AiFillEnvironment,
  AiFillProject,
  AiFillSetting,
  AiOutlineApi,
  AiOutlineBarChart,
  AiOutlineCloudUpload,
  AiOutlineCluster,
  AiOutlineGlobal,
  AiOutlineLink,
  AiOutlineSetting,
  AiOutlineSafety,
} from 'react-icons/ai';
import {
  BsCollection,
  BsGrid,
  BsDiagram3,
  BsFileEarmarkPerson,
  BsFillFileCodeFill,
  BsHddNetworkFill,
  BsLayers,
  BsPlugin,
  BsFileEarmarkCode,
  BsGear,
  BsBoxSeam,
  BsBoxes,
} from 'react-icons/bs';
import { RiUserSettingsFill } from 'react-icons/ri';
import { MdConfirmationNumber } from 'react-icons/md';
import { locationService } from './LocationService';
import { checkPermission } from '../utils/permission';
import { getPluginSrv } from './PluginService';
import { ExperimentalReleases, isExperimentalOn } from '../utils/experimental';
import { isPortalRoot, menuAt, pageMode, whenServerMode } from '../utils/hubBase';
import { pageRefusal } from '../utils/pageRefusal';
import type { PageRefusal } from '../utils/pageRefusal';
import type { PageMode } from '../utils/hubBase';
import { customisationService } from './CustomisationService';
import { menuShown } from '../utils/menus';

const defaultWorkspaces: Workspace[] = [
  {
    name: 'continuous-delivery',
    label: 'Continuous Delivery',
    rootRoute: '/applications',
    icon: <FaLayerGroup />,
  },

  {
    name: 'extension',
    label: 'Extension',
    rootRoute: '/addons',
    icon: <BsPlugin></BsPlugin>,
  },
  {
    name: 'admin',
    label: 'Admin Dashboard',
    rootRoute: '/clusters',
    icon: <AiFillSetting />,
  },
];

const defaultWorkspaceMenus: Menu[] = [
  // A portal's own pages, at its root.
  {
    catalog: 'Global Portal',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    to: '/',
    icon: <AiOutlineGlobal></AiOutlineGlobal>,
    label: 'Hubs',
    name: 'portal-hubs',
    relatedRoute: ['^/$'],
    portal: 'only',
  },
  {
    catalog: 'Global Portal',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    to: '/settings/hubs',
    icon: <AiOutlineSetting></AiOutlineSetting>,
    label: 'Manage Hubs',
    name: 'portal-manage-hubs',
    permission: { resource: 'hub:*', action: 'create' },
    relatedRoute: ['^/settings/hubs'],
    portal: 'only',
  },
  {
    catalog: 'Global Portal',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    to: '/all/releases',
    icon: <AiOutlineCloudUpload></AiOutlineCloudUpload>,
    label: 'Rollouts',
    name: 'portal-releases',
    experimental: ExperimentalReleases,
    permission: { resource: 'release:*', action: 'list' },
    relatedRoute: ['^/all/releases'],
    portal: 'only',
  },
  // Provisioning is not built yet: its items show what is coming.
  {
    catalog: 'Provisioning',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    name: 'provisioning-fleets',
    to: '',
    relatedRoute: [],
    icon: <BsCollection />,
    label: 'Fleets',
    comingSoon: true,
  },
  {
    catalog: 'Provisioning',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    allHubs: '/all/clusters',
    name: 'provisioning-clusters',
    to: '',
    relatedRoute: [],
    icon: <AiOutlineCluster />,
    label: 'Clusters',
    comingSoon: true,
  },
  {
    catalog: 'Provisioning',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    name: 'provisioning-cluster-blueprints',
    to: '',
    relatedRoute: [],
    icon: <BsDiagram3 />,
    label: 'Cluster Blueprints',
    comingSoon: true,
  },
  {
    catalog: 'Provisioning',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    name: 'provisioning-cluster-planes',
    to: '',
    relatedRoute: [],
    icon: <BsLayers />,
    label: 'Cluster Planes',
    comingSoon: true,
  },
  {
    catalog: 'Delivery',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    icon: <FaLayerGroup />,
    allHubs: '/all/applications',
    name: 'applications',
    label: 'Applications',
    to: '/applications',
    permission: { resource: 'project:?/application:*', action: 'list' },
    relatedRoute: ['/applications'],
  },
  {
    catalog: 'Delivery',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    to: '/shared-workflows',
    icon: <BsDiagram3 />,
    label: 'Workflows',
    name: 'shared-workflows',
    permission: { resource: 'project:?/workflow:*', action: 'list' },
    relatedRoute: ['/shared-workflows', /\/shared-workflows\/.*/],
  },
  {
    catalog: 'Delivery',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    to: '/project-configs',
    icon: <MdConfirmationNumber />,
    label: 'Configs',
    name: 'project-configs',
    permission: { resource: 'project:?/config:*', action: 'list' },
    relatedRoute: ['/project-configs'],
  },
  {
    catalog: 'Delivery',
    workspace: 'continuous-delivery',
    to: '/envs',
    type: MenuTypes.Workspace,
    icon: <AiFillEnvironment></AiFillEnvironment>,
    label: 'Environments',
    name: 'env-list',
    permission: { resource: 'project:?/environment:*', action: 'list' },
    relatedRoute: ['/envs'],
  },
  {
    catalog: 'Delivery',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    to: '/targets',
    icon: <AiFillCodeSandboxCircle></AiFillCodeSandboxCircle>,
    label: 'Targets',
    name: 'target-list',
    permission: { resource: 'target:*', action: 'list' },
    relatedRoute: ['/targets'],
  },
  {
    catalog: 'Operations',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    name: 'pipeline-list',
    to: '/pipelines',
    relatedRoute: [/projects\/.*\/pipelines\/.*/, '/pipelines'],
    icon: <BsHddNetworkFill></BsHddNetworkFill>,
    label: 'Pipelines',
    permission: { resource: 'project:?/pipeline:*', action: 'list' },
  },
  {
    catalog: 'Operations',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    name: 'reports',
    to: '/reports',
    relatedRoute: ['/reports'],
    icon: <AiOutlineBarChart />,
    label: 'Reports',
    permission: { resource: 'project:?/report:*', action: 'list' },
  },
  // Items not built yet show what is coming.
  {
    catalog: 'Operations',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    name: 'operations-coming',
    to: '',
    relatedRoute: [],
    icon: <BsGear />,
    label: 'Operations',
    comingSoon: true,
  },
  {
    catalog: 'Operations',
    workspace: 'continuous-delivery',
    type: MenuTypes.Workspace,
    name: 'operation-templates',
    to: '',
    relatedRoute: [],
    icon: <BsFileEarmarkCode />,
    label: 'Operation Templates',
    comingSoon: true,
  },
  {
    catalog: 'Extension',
    workspace: 'extension',
    type: MenuTypes.Workspace,
    to: '/addons',
    icon: <BsPlugin></BsPlugin>,
    label: 'Addons',
    allHubs: '/all/addons',
    name: 'addon-list',
    permission: { resource: 'addon:*', action: 'list' },
    relatedRoute: ['/addons', /\/manage\/plugins.*/],
  },
  {
    catalog: 'Extension',
    workspace: 'extension',
    type: MenuTypes.Workspace,
    name: 'modules-coming',
    to: '',
    relatedRoute: [],
    icon: <BsGrid />,
    label: 'Modules',
    comingSoon: true,
  },
  {
    catalog: 'Extension',
    workspace: 'extension',
    type: MenuTypes.Workspace,
    to: '/defkit',
    icon: <BsBoxes />,
    label: 'DefKit',
    name: 'defkit-list',
    // A module installs definitions, so it is listed to whoever may list them.
    permission: { resource: 'defkit:*', action: 'list' },
    relatedRoute: ['/defkit'],
  },
  {
    catalog: 'Extension',
    workspace: 'extension',
    type: MenuTypes.Workspace,
    to: '/definitions',
    icon: <BsFillFileCodeFill></BsFillFileCodeFill>,
    label: 'Definitions',
    allHubs: '/all/definitions',
    name: 'definition-list',
    permission: { resource: 'project:?/definition:*', action: 'list' },
    relatedRoute: ['/definitions'],
  },
  {
    catalog: 'Extension',
    workspace: 'extension',
    type: MenuTypes.Workspace,
    to: '/packages',
    icon: <BsBoxSeam />,
    label: 'Packages',
    name: 'package-list',
    // Packages are what definitions are written against, so whoever may
    // list definitions may list them.
    permission: { resource: 'package:*', action: 'list' },
    relatedRoute: ['/packages'],
  },
  {
    catalog: 'Admin',
    type: MenuTypes.Workspace,
    workspace: 'admin',
    to: '/clusters',
    icon: <AiOutlineCluster />,
    label: 'Clusters',
    allHubs: '/all/clusters',
    name: 'cluster-list',
    permission: { resource: 'cluster:*', action: 'list' },
    relatedRoute: ['/clusters'],
  },
  {
    catalog: 'Admin',
    workspace: 'admin',
    type: MenuTypes.Workspace,
    to: '/configs',
    icon: <MdConfirmationNumber></MdConfirmationNumber>,
    label: 'Global Configs',
    name: 'configs',
    permission: { resource: 'config:*', action: 'list' },
    relatedRoute: ['/configs'],
  },
  {
    catalog: 'Admin',
    workspace: 'admin',
    type: MenuTypes.Workspace,
    to: '/platform/projects',
    icon: <AiFillProject></AiFillProject>,
    label: 'Projects',
    allHubs: '/all/projects',
    name: 'project-list',
    permission: { resource: 'project:*', action: 'list' },
    relatedRoute: ['/platform/projects$'],
  },
  {
    catalog: 'Admin',
    workspace: 'admin',
    type: MenuTypes.Workspace,
    to: '/users',
    icon: <RiUserSettingsFill></RiUserSettingsFill>,
    label: 'Users',
    name: 'user-list',
    portal: 'also',
    permission: { resource: 'user:*', action: 'list' },
    relatedRoute: ['/users'],
  },
  {
    catalog: 'Admin',
    workspace: 'admin',
    type: MenuTypes.Workspace,
    to: '/roles',
    icon: <BsFileEarmarkPerson></BsFileEarmarkPerson>,
    label: 'Platform Roles',
    name: 'role-list',
    portal: 'also',
    permission: { resource: 'role:*', action: 'list' },
    relatedRoute: ['^/roles$'],
  },
  {
    catalog: 'Admin',
    workspace: 'admin',
    type: MenuTypes.Workspace,
    to: '/permission-sets',
    icon: <AiOutlineSafety></AiOutlineSafety>,
    label: 'Permission Sets',
    name: 'permission-sets',
    permission: { resource: 'permissionSet:*', action: 'list' },
    relatedRoute: ['^/permission-sets$'],
  },
  {
    catalog: 'Admin',
    workspace: 'admin',
    type: MenuTypes.Workspace,
    to: '/service-keys',
    icon: <AiOutlineApi></AiOutlineApi>,
    label: 'Service Keys',
    name: 'service-keys',
    portal: 'also',
    permission: { resource: 'serviceKey:*', action: 'list' },
    relatedRoute: ['^/service-keys$'],
  },
  {
    catalog: 'Admin',
    workspace: 'admin',
    type: MenuTypes.Workspace,
    to: '/integrations',
    icon: <AiOutlineLink></AiOutlineLink>,
    label: 'Integrations',
    name: 'token-integrations',
    portal: 'also',
    permission: { resource: 'tokenIntegration:*', action: 'list' },
    relatedRoute: ['^/integrations$'],
  },
  {
    catalog: 'Admin',
    workspace: 'admin',
    type: MenuTypes.Workspace,
    to: '/settings',
    icon: <AiFillSetting></AiFillSetting>,
    label: 'Settings',
    name: 'settings',
    portal: 'also',
    permission: { resource: 'systemSetting', action: 'update' },
    relatedRoute: ['^/settings$'],
  },
  {
    workspace: 'admin',
    type: MenuTypes.Workspace,
    to: '/settings/group-mappings',
    icon: <AiFillSetting></AiFillSetting>,
    label: 'Group Mappings',
    name: 'group-mappings',
    permission: { resource: 'role:*', action: 'update' },
    relatedRoute: ['^/settings/group-mappings$'],
  },
  {
    catalog: 'Admin',
    workspace: 'admin',
    type: MenuTypes.Workspace,
    to: '/settings/project-access',
    icon: <RiUserSettingsFill></RiUserSettingsFill>,
    label: 'Project Access',
    name: 'project-access',
    permission: { resource: 'project:*', action: 'delete' },
    relatedRoute: ['^/settings/project-access$'],
  },
];

export type LeftMenu = {
  catalog?: string;
  menus: Menu[];
};

/**
 * @public
 * A wrapper to generate the menu configs
 */
export interface MenuService {
  loadWorkspaces(user?: LoginUserInfo): Workspace[];

  loadCurrentWorkspace(): Workspace | undefined;

  loadMenus(workspace: Workspace, user: LoginUserInfo): LeftMenu[];

  loadSidebarMenus(user: LoginUserInfo): LeftMenu[];
  pageMode(portalRoot: boolean): PageMode;
  pageRefusal(user?: LoginUserInfo): PageRefusal | undefined;

  loadProjectMenus(p: Project): Menu[];

  loadApplicationEnvMenus(p: Project, app: ApplicationBase, env: EnvBinding): Menu[];

  loadPluginMenus(): Promise<Menu[]>;

  resetPluginMenus(): void;
}

/** @internal */
export class MenuWrapper implements MenuService {
  private menus: Menu[];
  private workspaces: Workspace[];
  private pluginLoaded: boolean;

  constructor() {
    this.menus = _.cloneDeep(defaultWorkspaceMenus);
    this.workspaces = _.cloneDeep(defaultWorkspaces);
    this.pluginLoaded = false;
  }

  loadPluginMenus = () => {
    if (this.pluginLoaded) {
      return Promise.resolve(this.menus);
    }
    // A portal has no plugins of its own; each hub's pages load that hub's.
    return whenServerMode().then(() => (isPortalRoot() ? this.menus : this.loadPlugins()));
  };

  private loadPlugins = () => {
    return getPluginSrv()
      .listAppPagePlugins()
      .then((plugins) => {
        plugins.map((plugin) => {
          plugin.includes?.map((include) => {
            if (!this.workspaces.find((w) => w.name === include.workspace.name)) {
              include.workspace.rootRoute = include.to;
              this.workspaces.push(include.workspace);
            }
            if (!this.menus.find((m) => m.name == include.name)) {
              const pluginMenu: Menu = {
                workspace: include.workspace.name,
                type: include.type,
                name: include.name,
                label: include.label,
                to: include.to,
                relatedRoute: include.relatedRoute,
                permission: include.permission,
                catalog: include.catalog,
              };
              this.menus.push(pluginMenu);
            }
          });
        });
        this.pluginLoaded = true;
        return Promise.resolve(this.menus);
      });
  };

  resetPluginMenus = () => {
    this.pluginLoaded = false;
    this.menus = _.cloneDeep(defaultWorkspaceMenus);
    this.workspaces = _.cloneDeep(defaultWorkspaces);
  };
  getWorkspace(name: string): Workspace | undefined {
    return this.workspaces.find((w) => w.name == name);
  }

  // This function should be called after calling the loadPluginMenus function
  loadCurrentWorkspace(): Workspace | undefined {
    let w: Workspace | undefined = undefined;
    this.menus.map((m) => {
      if (!w && this.matchMenu(m)) {
        w = this.getWorkspace(m.workspace);
      }
    });
    return w;
  }

  loadWorkspaces(user?: LoginUserInfo): Workspace[] {
    const availableWorkspaces = this.workspaces.filter((ws) => this.loadMenus(ws, user).length > 0);
    return availableWorkspaces;
  }

  // This function should be called after calling the loadPluginMenus function
  loadMenus(workspace: Workspace, user?: LoginUserInfo): LeftMenu[] {
    let menus: LeftMenu[] = [];
    this.menus
      .filter((menu) => menu.workspace == workspace.name)
      .map((menu) => {
        const shown = menuAt(menu, isPortalRoot());
        // Coming soon is the menu as declared: a portal shows a hub's menus greyed, not as unbuilt.
        if (
          !shown ||
          !menuShown(menu, customisationService.get()) ||
          !checkPermission(shown.permission, '?', user) ||
          (shown.experimental && !isExperimentalOn(shown.experimental))
        ) {
          return;
        }
        const catalog = menus.filter((m) => m.catalog == shown.catalog);
        const newMenu = Object.assign(shown, { active: this.matchMenu(shown) });
        if (catalog && catalog.length > 0) {
          catalog[0].menus.push(newMenu);
        } else {
          menus.push({ catalog: menu.catalog, menus: [newMenu] });
        }
      });
    return menus;
  }

  // loadSidebarMenus is every workspace's menus as one list of sections, so the
  // sidebar needs no workspace switch. The admin workspace's screens open from
  // the user's menu instead.
  loadSidebarMenus(user: LoginUserInfo): LeftMenu[] {
    const sections: LeftMenu[] = [];
    this.loadWorkspaces(user)
      .filter((ws) => ws.name !== 'admin')
      .forEach((ws) => {
        this.loadMenus(ws, user).forEach((section) => {
          const catalog = section.catalog || ws.label || ws.name;
          const existing = sections.find((s) => s.catalog === catalog);
          if (existing) {
            existing.menus.push(...section.menus);
          } else {
            sections.push({ catalog, menus: [...section.menus] });
          }
        });
      });
    return sections;
  }

  // pageMode is whether the current page belongs where it was opened.
  pageMode(portalRoot: boolean): PageMode {
    return pageMode(this.menus, locationService.getPathName(), portalRoot);
  }

  // pageRefusal is why the current page is refused as a whole, if it is.
  pageRefusal(user?: LoginUserInfo): PageRefusal | undefined {
    const shown = this.menus.map((m) => menuAt(m, isPortalRoot())).filter((m): m is Menu => !!m);
    return pageRefusal(shown, locationService.getPathName(), user);
  }

  matchMenu(menu: Menu): boolean {
    const currentPath = locationService.getPathName();
    let matched = false;
    menu.relatedRoute?.map((route) => {
      if (currentPath.match(route)) {
        matched = true;
      }
    });
    return matched;
  }

  loadProjectMenus(p: Project): Menu[] {
    return [];
  }

  loadApplicationEnvMenus(p: Project, app: ApplicationBase, env: EnvBinding): Menu[] {
    return [];
  }
}

/**
 * @public
 */
export let menuService: MenuService = new MenuWrapper();
