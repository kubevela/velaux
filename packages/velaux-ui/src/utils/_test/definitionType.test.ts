import { expect } from 'chai';

import { crateLineOf, definitionObject, compactType, crateReference, typeKey, typeShortName } from '../definitionType';

describe('definitionType', () => {
  it('names the object a type resolves to', () => {
    expect(definitionObject('webservice')).to.equal('webservice');
    expect(definitionObject('webservice@v2')).to.equal('webservice');
    expect(definitionObject('kserve/v1alpha1/inference-service')).to.equal('kserve-v1alpha1-inference-service');
    expect(definitionObject('kserve/v1alpha1/inference-service@v3')).to.equal('kserve-v1alpha1-inference-service');
    expect(definitionObject('v1/bucket')).to.equal('v1/bucket');
    expect(definitionObject(undefined)).to.equal('');
  });
  it('shortens a name past 253 characters with a hash, as KubeVela names the object', () => {
    const long = 'n'.repeat(300);
    const object = definitionObject(`kserve/v1alpha1/${long}`);
    expect(object.length).to.equal(253);
    expect(object).to.equal(`kserve-v1alpha1-${'n'.repeat(228)}-7a54e3cd`);
    expect(typeKey(`kserve/v1alpha1/${long}@v2`)).to.equal(`${object}@v2`);
  });
  it('keys a type with no slash, keeping its pin', () => {
    expect(typeKey('webservice@v2')).to.equal('webservice@v2');
    expect(typeKey('kserve/v1alpha1/inference-service')).to.equal('kserve-v1alpha1-inference-service');
    expect(typeKey('kserve/v1alpha1/inference-service@v3')).to.equal('kserve-v1alpha1-inference-service@v3');
  });
  it('gives the short name a default name is made from', () => {
    expect(typeShortName('kserve/v1alpha1/inference-service@v3')).to.equal('inference-service');
    expect(typeShortName('webservice@v2')).to.equal('webservice');
    expect(typeShortName('webservice')).to.equal('webservice');
  });
});

describe('crateLineOf', () => {
  it('is the line a crate type follows', () => {
    expect(crateLineOf('cert-manager/v1alpha1/certificate')).to.equal('v1alpha1');
    expect(crateLineOf('cert-manager/v2/certificate@v3')).to.equal('v2');
  });
  it('is undefined for a type outside any crate', () => {
    expect(crateLineOf('webservice')).to.equal(undefined);
    expect(crateLineOf('webservice@v2')).to.equal(undefined);
    expect(crateLineOf('a/latest/b')).to.equal(undefined);
    expect(crateLineOf(undefined)).to.equal(undefined);
  });
});

describe('compactType', () => {
  it('names a crate type by its own name', () => {
    expect(compactType('cert-manager/v1alpha1/certificate')).to.equal('certificate');
    expect(compactType('cert-manager/v1alpha1/certificate@v2')).to.equal('certificate');
  });
  it('names any other type as written, without its pin', () => {
    expect(compactType('scaler')).to.equal('scaler');
    expect(compactType('scaler@v2')).to.equal('scaler');
    expect(compactType('a/latest/b')).to.equal('a/latest/b');
  });
});

describe('crateReference', () => {
  it('is a crate type as written, without its pin', () => {
    expect(crateReference('kit/v1alpha1/web')).to.equal('kit/v1alpha1/web');
    expect(crateReference('kit/v1alpha1/web@v2')).to.equal('kit/v1alpha1/web');
  });
  it('is nothing for any other type', () => {
    expect(crateReference('webservice')).to.equal(undefined);
    expect(crateReference('v1/bucket')).to.equal(undefined);
    expect(crateReference(undefined)).to.equal(undefined);
  });
});
