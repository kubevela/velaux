import { expect } from 'chai';

import {
  redirectedForm,
  redirectLink,
  redirectsFor,
  redirectTargetName,
  renamedComponent,
  renamedPolicy,
  renamedSource,
  renamedSteps,
  renamedTrait,
} from '../redirects';

const redirected = (to: string, denied?: boolean) => ({
  redirects: [{ kind: 'ComponentDefinition', type: 'webservice', redirectedTo: to, denied }],
});

describe('redirectsFor', () => {
  it('finds nothing where no env reports a redirect', () => {
    expect(redirectsFor([{ envName: 'dev', status: {} }], 'ComponentDefinition', 'webservice')).to.deep.equal([]);
    expect(redirectsFor(undefined, 'ComponentDefinition', 'webservice')).to.deep.equal([]);
  });
  it('shows one redirect without envs where every env reports it', () => {
    const statuses = [
      { envName: 'dev', status: redirected('webservice-v2') },
      { envName: 'prod', status: redirected('webservice-v2') },
    ];
    expect(redirectsFor(statuses, 'ComponentDefinition', 'webservice')).to.deep.equal([
      { redirectedTo: 'webservice-v2', denied: false },
    ]);
  });
  it('names the envs where the envs differ', () => {
    const statuses = [
      { envName: 'dev', status: {} },
      { envName: 'prod', status: redirected('webservice-v2') },
    ];
    expect(redirectsFor(statuses, 'ComponentDefinition', 'webservice')).to.deep.equal([
      { redirectedTo: 'webservice-v2', denied: false, envs: ['prod'] },
    ]);
  });
  it('keeps a denied redirect apart from a permitted one', () => {
    const statuses = [
      { envName: 'dev', status: redirected('webservice-v2') },
      { envName: 'prod', status: redirected('webservice-v2', true) },
    ];
    expect(redirectsFor(statuses, 'ComponentDefinition', 'webservice')).to.deep.equal([
      { redirectedTo: 'webservice-v2', denied: false, envs: ['dev'] },
      { redirectedTo: 'webservice-v2', denied: true, envs: ['prod'] },
    ]);
  });
  it('matches the kind and the type as written', () => {
    const statuses = [{ envName: 'dev', status: redirected('webservice-v2') }];
    expect(redirectsFor(statuses, 'TraitDefinition', 'webservice')).to.deep.equal([]);
    expect(redirectsFor(statuses, 'ComponentDefinition', 'webservice@v1')).to.deep.equal([]);
  });
  it('leaves out an env with no status to compare', () => {
    const statuses = [{ envName: 'dev' }, { envName: 'prod', status: redirected('webservice-v2') }];
    expect(redirectsFor(statuses, 'ComponentDefinition', 'webservice')).to.deep.equal([
      { redirectedTo: 'webservice-v2', denied: false },
    ]);
  });
});

describe('redirectLink', () => {
  it("links to the replacing definition's page for the project", () => {
    expect(redirectLink('ComponentDefinition', 'webservice-v2', 'shop')).to.equal(
      '/definitions/component/webservice-v2/doc?project=shop'
    );
  });
  it("links a crate's definition by its object name", () => {
    expect(redirectLink('TraitDefinition', 'kit/v1/scaler', '')).to.equal('/definitions/trait/kit-v1-scaler/doc');
  });
});

describe('redirectedForm', () => {
  it('says nothing of a definition found by its own name', () => {
    expect(redirectedForm({ name: 'webservice' })).to.equal(undefined);
    expect(redirectedForm(undefined)).to.equal(undefined);
  });
  it('names the type written and the definition whose form is shown', () => {
    expect(redirectedForm({ name: 'webservice-v2', redirectedFrom: 'webservice' })).to.deep.equal({
      from: 'webservice',
      to: 'webservice-v2',
    });
  });
  it("names a crate's definition as Applications name it", () => {
    expect(redirectedForm({ name: 'kit-v1-scaler', type: 'kit/v1/scaler', redirectedFrom: 'scaler' })).to.deep.equal({
      from: 'scaler',
      to: 'kit/v1/scaler',
    });
  });
});

describe('renaming a redirected type', () => {
  it('renames a component by its type alone', () => {
    expect(renamedComponent('webservice-v2')).to.deep.equal({ useType: 'webservice-v2' });
  });
  it('renames a trait, sending its properties as written', () => {
    expect(
      renamedTrait({ type: 'old-scaler', alias: 'Scale', description: 'd', properties: { replicas: 2 } }, 'scaler')
    ).to.deep.equal({
      type: 'old-scaler',
      alias: 'Scale',
      description: 'd',
      properties: '{"replicas":2}',
      useType: 'scaler',
    });
  });
  it('renames a policy, keeping its env, properties and workflow bindings', () => {
    const detail = {
      name: 'topo',
      type: 'old-topology',
      alias: 'Topology',
      description: '',
      envName: 'prod',
      properties: { clusters: ['local'] },
      workflowPolicyBind: [{ name: 'wf', steps: ['deploy'] }],
      createTime: '',
      creator: '',
      updateTime: '',
    };
    expect(renamedPolicy(detail, 'topology')).to.deep.equal({
      type: 'topology',
      alias: 'Topology',
      description: '',
      envName: 'prod',
      properties: '{"clusters":["local"]}',
      workflowPolicyBind: [{ name: 'wf', steps: ['deploy'] }],
    });
  });
  it('renames a source, keeping its properties and auto update', () => {
    expect(
      renamedSource({ name: 'cfg', type: 'old-cfg', properties: { a: 1 }, autoUpdate: true }, 'cfg-v2')
    ).to.deep.equal({ type: 'cfg-v2', properties: '{"a":1}', autoUpdate: true });
    expect(renamedSource({ name: 'cfg', type: 'old-cfg' }, 'cfg-v2')).to.deep.equal({
      type: 'cfg-v2',
      properties: '',
      autoUpdate: undefined,
    });
  });
  it('renames every step of the type, in groups too, and nothing else', () => {
    const steps = [
      { name: 'a', type: 'old-notify', properties: { x: 1 } },
      { name: 'b', type: 'deploy' },
      { name: 'g', type: 'step-group', subSteps: [{ name: 'c', type: 'old-notify' }] },
    ];
    expect(renamedSteps(steps as any, 'old-notify', 'notify')).to.deep.equal([
      { name: 'a', type: 'notify', properties: { x: 1 } },
      { name: 'b', type: 'deploy' },
      { name: 'g', type: 'step-group', subSteps: [{ name: 'c', type: 'notify' }] },
    ]);
  });
});

describe('redirectTargetName', () => {
  it('is the short name of a type replaced by another name', () => {
    expect(redirectTargetName('webservice', 'webservice-v2')).to.equal('webservice-v2');
    expect(redirectTargetName('kit/v1alpha1/web', 'kit/v2alpha1/site')).to.equal('site');
  });
  it('adds the line when a crate type moves to the same name on another line', () => {
    expect(redirectTargetName('kit/v1alpha1/web', 'kit/v2alpha1/web')).to.equal('web (v2alpha1)');
    expect(redirectTargetName('web', 'kit/v1alpha1/web')).to.equal('web (v1alpha1)');
  });
});
