import type { AppliedResource, ApplicationComponent, ComponentStatus } from '@velaux/data';

import type { ResourceOrigin } from '../../../../components/TreeGraph/interface';
import { definitionObject } from '../../../../utils/definitionType';

// auxiliary is the trait KubeVela records for a resource a component's own
// template outputs, beside its workload: the component's, not a trait's.
const auxiliary = 'AuxiliaryWorkload';

// resourceOrigin is the component that applied a resource, with its type, and
// the trait that did where a trait did, named as the application writes it,
// each with the health its status reports on the resource's cluster; none
// where no component is recorded.
export function resourceOrigin(
  res: AppliedResource,
  components: ApplicationComponent[] = [],
  services: ComponentStatus[] = []
): ResourceOrigin | undefined {
  if (!res.component) {
    return undefined;
  }
  const component = components.find((c) => c.name === res.component);
  const type = component?.componentType;
  // KubeVela records the trait's definition object, which for a crate's trait
  // is not the crate/line/name the application gives.
  const stored = res.trait && res.trait !== auxiliary ? res.trait : undefined;
  const trait = stored && (component?.traits?.find((t) => definitionObject(t.type) === stored)?.type || stored);
  const cluster = res.cluster || 'local';
  const service = services.find((s) => s.name === res.component && (s.cluster || 'local') === cluster);
  const traitStatus = trait ? service?.traits?.find((t) => t.type === trait || t.type === stored) : undefined;
  return {
    component: res.component,
    ...(type ? { type } : {}),
    ...(trait ? { trait } : {}),
    ...(service ? { healthy: service.healthy, message: service.message || undefined } : {}),
    ...(traitStatus
      ? {
          traitHealthy: traitStatus.healthy,
          traitPending: traitStatus.pending,
          traitMessage: traitStatus.message || undefined,
        }
      : {}),
  };
}
