import type { TargetCluster } from '@velaux/data';

type BindingTarget = { cluster?: { clusterName: string; namespace?: string } };
type Binding = { targets?: BindingTarget[] };
type Distribution = { name: string; targets?: TargetCluster[] };

// distributionName is the distribution a project Config is sent out by, the
// one the project's Configs page writes too.
export function distributionName(config: string): string {
  return 'distribute-' + config;
}

// distributionTargets are where a Config picked for an application goes: the
// application's targets added to those its distribution already reaches, each once.
export function distributionTargets(bindings: Binding[], existing?: Distribution): TargetCluster[] {
  const targets: TargetCluster[] = [];
  const seen = new Set<string>();
  const add = (t: TargetCluster) => {
    const key = `${t.clusterName || ''}/${t.namespace}`;
    if (t.namespace && !seen.has(key)) {
      seen.add(key);
      targets.push({ clusterName: t.clusterName, namespace: t.namespace });
    }
  };
  (existing?.targets || []).forEach(add);
  bindings.forEach((b) =>
    (b.targets || []).forEach(
      (t) => t.cluster && add({ clusterName: t.cluster.clusterName, namespace: t.cluster.namespace || '' })
    )
  );
  return targets;
}

// reachesAll is whether a distribution already sends the Config to every target.
export function reachesAll(targets: TargetCluster[], existing?: Distribution): boolean {
  return !!existing && targets.length === (existing.targets || []).length;
}

// DistributionRefusal is why a distribution was refused: the cluster restricts
// ref-objects, the component type its copy runs as, or anything else.
export type DistributionRefusal = 'restricted' | 'failed';

export function distributionRefusal(err: any): DistributionRefusal {
  const message: string = (err && (err.Message || err.message)) || '';
  return message.includes('"ref-objects" is restricted') ? 'restricted' : 'failed';
}

// targetNamespaces names where a distribution goes, for a message.
export function targetNamespaces(targets: TargetCluster[]): string {
  return Array.from(new Set(targets.map((t) => t.namespace))).join(', ');
}

// deleteDistributionParams asks the server to delete a distribution's copies from its
// targets with it, or with keepCopies to leave them there.
export function deleteDistributionParams(keepCopies: boolean): { params?: { keepCopies: boolean } } {
  return keepCopies ? { params: { keepCopies: true } } : {};
}

// distributionStepReason is the sentence that says why a distribution's step failed: KubeVela
// nests each error as "... [(<cause>)]", and an apply refusal opens with its option's name.
export function distributionStepReason(message: string): string {
  let reason = message;
  for (;;) {
    const open = reason.indexOf('[(');
    const close = reason.lastIndexOf(')]');
    if (open < 0 || close <= open) {
      break;
    }
    reason = reason.slice(open + 2, close);
  }
  return reason.replace(/^cannot apply ApplyOption:\s*/, '').trim();
}
