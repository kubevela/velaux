import { expect } from 'chai';

import {
  configList,
  configScope,
  configTemplates,
  creatableTemplates,
  listedConfig,
  listedTemplates,
  mergeConfigs,
  namedTemplates,
  ownConfigs,
} from '../configSource';

describe('configs options source', () => {
  it('names one template', () => {
    expect(configTemplates('configs:image-registry')).to.deep.equal(['image-registry']);
  });

  it('names several templates, separated by commas', () => {
    expect(configTemplates('configs:huggingface-credentials, s3-credentials,')).to.deep.equal([
      'huggingface-credentials',
      's3-credentials',
    ]);
  });

  it('names no template for any other source', () => {
    expect(configTemplates('clusters')).to.deep.equal([]);
    expect(configTemplates('configs:')).to.deep.equal([]);
  });

  it('reads the templates before a scope', () => {
    expect(configTemplates('configs:hf-creds,s3-creds;scope=project')).to.deep.equal(['hf-creds', 's3-creds']);
  });

  it('reads the Configs from the namespace unless the source names a scope', () => {
    expect(configScope('configs:hf-creds')).to.equal('namespace');
    expect(configScope('configs:hf-creds;scope=project')).to.equal('project');
    expect(configScope('configs:hf-creds ; scope = shared')).to.equal('shared');
    expect(configScope('configs:hf-creds;scope=elsewhere')).to.equal('namespace');
  });

  it('offers each Config once, in the order its template was named', () => {
    const merged = mergeConfigs([
      [{ name: 'hf-token' }, { name: 'shared' }],
      [{ name: 'shared' }, { name: 'minio', alias: 'MinIO' }],
    ]);
    expect(merged).to.deep.equal([{ name: 'hf-token' }, { name: 'shared' }, { name: 'minio', alias: 'MinIO' }]);
  });

  it("reads the namespace and project scopes from the application's project", () => {
    expect(configList('namespace', 'shop')).to.deep.equal({ project: 'shop' });
    expect(configList('project', 'shop')).to.deep.equal({ project: 'shop' });
  });

  it('reads the shared Configs for the shared scope, or with no project to read', () => {
    expect(configList('shared', 'shop')).to.deep.equal({});
    expect(configList('namespace', undefined)).to.deep.equal({});
  });

  it('offers a new Config only the templates a source names, in its order', () => {
    const templates = [
      { name: 's3-credentials', namespace: 'vela-system' },
      { name: 'image-registry', namespace: 'vela-system' },
      { name: 'huggingface-credentials', namespace: 'shop' },
    ];
    expect(namedTemplates(templates, ['huggingface-credentials', 's3-credentials'])).to.deep.equal([
      { name: 'huggingface-credentials', namespace: 'shop' },
      { name: 's3-credentials', namespace: 'vela-system' },
    ]);
    expect(namedTemplates(templates, undefined)).to.deep.equal(templates);
  });

  it("keeps only the project's own Configs from a project's list", () => {
    const list = [{ name: 'hf-token' }, { name: 'ghcr-pull', shared: true }, { name: 'team', shared: false }];
    expect(ownConfigs(list)).to.deep.equal([{ name: 'hf-token' }, { name: 'team', shared: false }]);
  });

  it('lists each named template, or every Config when the source names none', () => {
    expect(listedTemplates('configs:hf-creds,s3-creds')).to.deep.equal(['hf-creds', 's3-creds']);
    expect(listedTemplates('configs:')).to.deep.equal([undefined]);
    expect(listedTemplates('configs:;scope=project')).to.deep.equal([undefined]);
  });

  it('makes a new Config from the named templates, or from any when the source names none', () => {
    expect(creatableTemplates('configs:hf-creds')).to.deep.equal(['hf-creds']);
    expect(creatableTemplates('configs:')).to.equal(undefined);
  });

  it('distributes only a value that names a listed Config', () => {
    const options = [{ label: 'Docker Hub', value: 'docker-hub' }];
    expect(listedConfig('docker-hub', options)).to.equal(true);
    expect(listedConfig('docker', options)).to.equal(false);
    expect(listedConfig('', options)).to.equal(false);
    expect(listedConfig(undefined, options)).to.equal(false);
  });
});
