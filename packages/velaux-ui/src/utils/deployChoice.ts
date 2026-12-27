// What the Deploy dialog starts on: an environment, and a workflow for it.

type WorkflowChoice = { name: string; envName: string; default?: boolean };

// deployEnv is the environment the dialog opens on: the one asked for, else
// the application's first.
export function deployEnv(envName: string | undefined, envBindings: Array<{ name: string }> | undefined) {
  return envName || envBindings?.[0]?.name;
}

// deployWorkflow is the workflow picked for env: its default, else its only
// workflow, else none. An application has one default workflow, so every
// other environment relies on the second rule.
export function deployWorkflow(workflows: WorkflowChoice[] | undefined, env: string | undefined): string {
  const own = (workflows || []).filter((w) => !!env && w.envName === env);
  const chosen = own.find((w) => w.default) || (own.length === 1 ? own[0] : undefined);
  return chosen ? chosen.name : '';
}
