import type {
  ApplicationPolicyDetail,
  ApplicationSource,
  Trait,
  TypeRedirect,
  UpdatePolicyRequest,
} from '@velaux/data';

import { compactType, crateLineOf, definitionObject } from './definitionType';
import { definitionPlaceQuery } from './definitionPlace';

// RedirectStatusIn is an env's status, as far as its redirected types go.
export interface RedirectStatusIn {
  envName: string;
  status?: { redirects?: TypeRedirect[] };
}

// RedirectShown is where a type is redirected: the definition replacing it,
// whether the Application's user is denied it, and the envs it holds in when
// the envs differ.
export interface RedirectShown {
  redirectedTo: string;
  denied: boolean;
  envs?: string[];
}

// redirectsFor is where KubeVela redirected the type of kind, as written, in
// each env reporting a status. Envs that agree are one entry; envs are named
// only where they do not all agree, an env with no redirect for the type
// counting as one that differs.
export function redirectsFor(statuses: RedirectStatusIn[] | undefined, kind: string, type: string): RedirectShown[] {
  const reporting = (statuses || []).filter((s) => s.status);
  const groups: Array<RedirectShown & { envs: string[] }> = [];
  reporting.forEach(({ envName, status }) => {
    const r = (status?.redirects || []).find((x) => x.kind === kind && x.type === type);
    if (!r) {
      return;
    }
    const denied = !!r.denied;
    const group = groups.find((g) => g.redirectedTo === r.redirectedTo && g.denied === denied);
    if (group) {
      group.envs.push(envName);
    } else {
      groups.push({ redirectedTo: r.redirectedTo, denied, envs: [envName] });
    }
  });
  const everywhere = groups.length === 1 && groups[0].envs.length === reporting.length;
  return groups.map((g) => (everywhere ? { redirectedTo: g.redirectedTo, denied: g.denied } : g));
}

// definitionTypeOfKind is the definition route's type for each kind.
const definitionTypeOfKind: Record<string, string> = {
  ComponentDefinition: 'component',
  TraitDefinition: 'trait',
  PolicyDefinition: 'policy',
  WorkflowStepDefinition: 'workflowstep',
  SourceDefinition: 'source',
};

// redirectTargetName is the definition a type is redirected to, as a tag
// names it: by its short name, with its line when the type keeps its name and
// moves line, so the tag never names the type it is on.
export function redirectTargetName(from: string, to: string): string {
  const name = compactType(to);
  const line = crateLineOf(to);
  return line && name === compactType(from) ? `${name} (${line})` : name;
}

// redirectLink is the page of the definition a type of kind is redirected to,
// found as the project's Applications find it.
export function redirectLink(kind: string, redirectedTo: string, project: string): string {
  const type = definitionTypeOfKind[kind] || 'component';
  return `/definitions/${type}/${definitionObject(redirectedTo)}/doc${definitionPlaceQuery({ project })}`;
}

// RedirectedForm is a form shown for the definition replacing the type
// written: from is the type as written, to the definition as Applications name it.
export interface RedirectedForm {
  from: string;
  to: string;
}

// redirectedForm says whether a definition's detail was found by a redirect,
// as the definition lookup reports it.
export function redirectedForm(
  detail: { name: string; type?: string; redirectedFrom?: string } | undefined
): RedirectedForm | undefined {
  if (!detail?.redirectedFrom) {
    return undefined;
  }
  return { from: detail.redirectedFrom, to: detail.type || detail.name };
}

// renamedComponent is the update that renames a component's type to the
// definition replacing it; its properties stay as written.
export function renamedComponent(to: string): { useType: string } {
  return { useType: to };
}

// renamedTrait is the update that renames a trait's type, sending the rest of
// the trait as it is.
export function renamedTrait(trait: Trait, to: string): Trait & { properties: string; useType: string } {
  return { ...trait, properties: JSON.stringify(trait.properties || {}), useType: to };
}

// renamedPolicy is the policy update that renames its type, sending the rest
// of the policy, its workflow bindings included, as it is.
export function renamedPolicy(policy: ApplicationPolicyDetail, to: string): UpdatePolicyRequest {
  return {
    type: to,
    alias: policy.alias,
    description: policy.description,
    envName: policy.envName,
    properties: JSON.stringify(policy.properties || {}),
    workflowPolicyBind: policy.workflowPolicyBind,
  };
}

// renamedSource is the source update that renames its type, sending the rest
// of the source as it is.
export function renamedSource(
  source: ApplicationSource,
  to: string
): { type: string; properties: string; autoUpdate?: boolean } {
  return {
    type: to,
    properties: source.properties ? JSON.stringify(source.properties) : '',
    autoUpdate: source.autoUpdate,
  };
}

// renamedSteps renames every step of type from, in groups too, to the
// definition replacing it.
export function renamedSteps<T extends { type: string; subSteps?: T[] }>(steps: T[], from: string, to: string): T[] {
  return steps.map((s) => {
    const renamed = s.type === from ? { ...s, type: to } : s;
    return s.subSteps ? { ...renamed, subSteps: renamedSteps(s.subSteps, from, to) } : renamed;
  });
}
