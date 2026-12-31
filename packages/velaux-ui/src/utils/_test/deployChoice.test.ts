import { expect } from 'chai';

import { deployEnv, deployWorkflow } from '../deployChoice';

const wf = (name: string, envName: string, isDefault = false) => ({ name, envName, default: isDefault });

describe('deploy choice', () => {
  const workflows = [wf('dev-wf', 'dev', true), wf('prod-wf', 'prod'), wf('qa-a', 'qa'), wf('qa-b', 'qa')];

  it("picks the environment's default workflow", () => {
    expect(deployWorkflow(workflows, 'dev')).to.equal('dev-wf');
  });

  it("picks an environment's only workflow, though another env holds the default", () => {
    expect(deployWorkflow(workflows, 'prod')).to.equal('prod-wf');
  });

  it('leaves the choice to the user when an environment has several and none is default', () => {
    expect(deployWorkflow(workflows, 'qa')).to.equal('');
  });

  it('picks nothing before the workflows or the environment are known', () => {
    expect(deployWorkflow(undefined, 'dev')).to.equal('');
    expect(deployWorkflow(workflows, undefined)).to.equal('');
  });

  it('opens on the environment asked for, else the first', () => {
    const envs = [{ name: 'dev' }, { name: 'prod' }];
    expect(deployEnv('prod', envs)).to.equal('prod');
    expect(deployEnv(undefined, envs)).to.equal('dev');
    expect(deployEnv(undefined, [])).to.equal(undefined);
    expect(deployEnv(undefined, undefined)).to.equal(undefined);
  });
});
