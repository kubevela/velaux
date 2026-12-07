import type {
  AllHubsListResponse,
  ListHubsResponse,
  ListPermissionActionsResponse,
  PermissionAction,
} from '@velaux/data';

import { get } from '../../api/request';
import { listPermissionActions } from '../../api/permission_set';
import { getProjectList } from '../../api/project';
import { isPortalRoot, whenServerMode } from '../../utils/hubBase';
import { mergeKnown } from '../PermissionPicker/picker';

/** RuleChoices is what a rule may name: the resources and actions, and the projects. */
export type RuleChoices = { known: PermissionAction[]; projects: string[] };

/**
 * ruleChoices is what a rule may name where it is used: here, or on a portal's
 * root, on its hubs, since a key's rules are checked there.
 */
export async function ruleChoices(): Promise<RuleChoices> {
  const mode = await whenServerMode();
  if (!isPortalRoot(mode)) {
    const [actions, projects] = await Promise.all([
      listPermissionActions(),
      getProjectList({ page: 0, pageSize: 0 }) as Promise<{ projects?: { name: string }[] } | undefined>,
    ]);
    return {
      known: (actions && actions.resources) || [],
      projects: ((projects && projects.projects) || []).map((p) => p.name),
    };
  }
  const [hubs, own, projects] = await Promise.all([
    get('/api/v1/hubs', { customError: true }).catch(() => undefined) as Promise<ListHubsResponse | undefined>,
    listPermissionActions(),
    get('/api/v1/all/projects', { customError: true }).catch(() => undefined) as Promise<
      AllHubsListResponse<{ name: string }> | undefined
    >,
  ]);
  const onHubs = await Promise.all(
    ((hubs && hubs.hubs) || []).map(
      (h) =>
        get(`/hubs/${h.name}/api/v1/permission_actions`, { customError: true })
          .then((r: ListPermissionActionsResponse | undefined) => (r && r.resources) || [])
          .catch(() => []) as Promise<PermissionAction[]>
    )
  );
  const names = new Set(((projects && projects.items) || []).map((i) => i.item.name));
  return {
    known: mergeKnown([...onHubs, (own && own.resources) || []]),
    projects: Array.from(names).sort(),
  };
}
