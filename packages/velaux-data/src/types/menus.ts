import { ResourceAction } from './permission';

export interface Workspace {
  name: string;
  icon?: string | React.ReactNode;
  label?: string;
  rootRoute: string;
}

type Route = RegExp | string;

export enum MenuTypes {
  Workspace = 'Workspace',
  ApplicationEnv = 'ApplicationEnv',
  Project = 'Project',
}

export type MenuType = MenuTypes.Workspace | MenuTypes.ApplicationEnv | MenuTypes.Project;

export interface Menu {
  workspace: string;
  type: MenuType;
  catalog?: string;
  name: string;
  label: string;
  to: string;
  href?: string;
  relatedRoute: Route[];
  icon?: string | React.ReactNode;
  permission?: ResourceAction;
  active?: boolean;
  // comingSoon shows the item greyed out, leading nowhere.
  comingSoon?: boolean;
  // portal is where the menu shows when VelaUX is a portal: only at its root,
  // or there as well as on hubs. Unset, it shows on hubs only.
  portal?: 'only' | 'also';
  // allHubs is the All Hubs page the menu opens at a portal's root.
  allHubs?: string;
  // experimental is the experimental feature the menu belongs to: it shows,
  // marked Experimental, only while an admin has switched that on.
  experimental?: string;
  // onlyOnHubs greys a menu at a portal's root that only a hub's pages have.
  onlyOnHubs?: boolean;
}
