import { Button, Checkbox, Dialog, Field, Form, Input, Message, Radio, Select, Table } from '@alifd/next';
import React, { Component, Fragment } from 'react';
import CopyToClipboard from 'react-copy-to-clipboard';
import { connect } from 'dva';
import { Link } from 'dva/router';
import { AiOutlineCopy, AiOutlineDelete } from 'react-icons/ai';

import {
  createServiceKey,
  getPortalTrust,
  listServiceKeys,
  revokeServiceKey,
  updatePortalTrust,
} from '../../api/service_key';
import { listPermissionSets } from '../../api/permission_set';
import { getMachineAccess } from '../../api/token_integration';
import { getUserList } from '../../api/users';
import { If } from '../../components/If';
import { ListTitle } from '../../components/ListTitle';
import Permission from '../../components/Permission';
import { RowAction } from '../../components/RowAction';
import { checkPermission } from '../../utils/permission';
import { StatusBadge } from '../../components/StatusBadge';
import { Translation } from '../../components/Translation';
import type {
  CreateServiceKeyResponse,
  JobIssuer,
  LoginUserInfo,
  PermissionAction,
  PermissionSet,
  PortalTrust,
  ServiceKey,
  User,
} from '@velaux/data';
import { isPortalRoot, whenServerMode } from '../../utils/hubBase';
import { expiryChoices } from './expiry';
import { RulesField } from '../../components/RulesField';
import { ruleChoices } from '../../components/RulesField/choices';
import { fromDrafts } from '../../components/RuleEditor/rules';
import type { DraftRule } from '../../components/RuleEditor/rules';
import { heldToText, keyKinds, keySetChoices } from './permissions';
import type { KeysOff } from './permissions';
import { checkName, momentDate } from '../../utils/common';
import { locale } from '../../utils/locale';

import './index.less';

const noTime = '0001-01-01T00:00:00Z';

/** A time the server sends as its zero value is no time at all. */
function timeOf(t?: string): string | undefined {
  return t && t !== noTime ? t : undefined;
}

// scopeLabels names each kind of key.
const scopeLabels: Record<string, string> = {
  portal: 'Portal Access Key',
  personal: 'Personal Access Key',
  service: 'Service Access Key',
};

// limited is a kind of key held to the permission sets it names.
const limited = (scope: string) => scope === 'personal' || scope === 'service';

// hubLabelsOf is where a key made on a Global Portal reaches.
const hubLabelsOf = (k: ServiceKey) =>
  k.hubLabels && k.hubLabels.length ? (
    <>
      Hubs labelled{' '}
      {k.hubLabels.map((l) => (
        <code key={l}>{l} </code>
      ))}
    </>
  ) : (
    'Every hub'
  );

// entries is what was typed in, one per line or comma separated.
const entries = (v?: string) =>
  (v || '')
    .split(/[\s,]+/)
    .map((n) => n.trim())
    .filter(Boolean);

type State = {
  keys: ServiceKey[];
  // maxHours is the longest a key made here may live.
  maxHours: number;
  isLoading: boolean;
  creating: boolean;
  created?: CreateServiceKeyResponse;
  // portal is a Global Portal's own keys, personal and service ones;
  // otherwise a hub's, which may also be portal access keys.
  portal: boolean;
  // accounts is the service accounts made here, which service keys act as.
  accounts: User[];
  // trust is how this hub tells who a portal is calling for.
  trust?: PortalTrust;
  // keysOff is which kinds of key are refused here.
  keysOff: KeysOff;
  // jobIssuers is the CI providers being edited under portal trust.
  jobIssuers: JobIssuer[];
  // serviceAccounts is every service account here, for CI jobs to act as.
  serviceAccounts: User[];
  // sets is the permission sets here, for those who may list them.
  sets: PermissionSet[];
  // actions is every resource and action a rule can name.
  actions: PermissionAction[];
  // ownRules is the rules of its own the key being made holds, beside its sets.
  ownRules: DraftRule[];
  // projects is the projects here, for rules held to some of them.
  projects: string[];
};

type Props = { userInfo?: LoginUserInfo };

@connect((store: any) => {
  return { ...store.user };
})
class ServiceKeys extends Component<Props, State> {
  field: Field;
  trustField: Field;

  constructor(props: Props) {
    super(props);
    this.state = {
      keys: [],
      maxHours: 90 * 24,
      isLoading: false,
      creating: false,
      portal: false,
      accounts: [],
      keysOff: {},
      jobIssuers: [],
      serviceAccounts: [],
      sets: [],
      actions: [],
      ownRules: [],
      projects: [],
    };
    this.field = new Field(this);
    this.trustField = new Field(this);
  }

  componentDidMount() {
    this.list();
    getMachineAccess().then(
      (access) =>
        access &&
        this.setState({
          keysOff: { personalKeysOff: access.personalKeysOff, serviceKeysOff: access.serviceKeysOff },
        })
    );
    listPermissionSets().then((res) => res && this.setState({ sets: res.permissionSets || [] }));
    ruleChoices().then(({ known, projects }) => this.setState({ actions: known, projects }));
    whenServerMode().then(() => {
      const portal = isPortalRoot();
      this.setState({ portal });
      if (!portal) {
        getPortalTrust().then((trust) => {
          if (trust) {
            this.setState({ trust, jobIssuers: trust.jobIssuers || [] });
            this.trustField.setValues(trust);
          }
        });
        getUserList({ name: '', page: 1, pageSize: 100 }).then((res: { users?: User[] }) =>
          this.setState({ serviceAccounts: ((res && res.users) || []).filter((u) => u.service) })
        );
      }
    });
  }

  saveTrust = () => {
    this.trustField.validate((errors: any, values: any) => {
      if (errors) {
        return;
      }
      updatePortalTrust({
        issuer: (values.issuer || '').trim() || undefined,
        audience: (values.audience || '').trim() || undefined,
        portalKey: (values.portalKey || '').trim() || undefined,
        allowNames: !!values.allowNames,
        portalRoles: values.portalRoles || undefined,
        portalProjectRoles: values.portalProjectRoles || undefined,
        jobIssuers: this.state.jobIssuers
          .map((j) => ({ issuer: j.issuer.trim(), audience: j.audience.trim() }))
          .filter((j) => j.issuer || j.audience),
        jobAccounts: values.jobAccounts || [],
        allowedConnectors: values.allowedConnectors || [],
        requiredGroups: values.requiredGroups || [],
      }).then((trust) => {
        if (trust) {
          this.setState({ trust });
          Message.success(<Translation>Portal trust saved</Translation>);
        }
      });
    });
  };

  // setJobIssuer changes one CI provider row; a missing row is added.
  setJobIssuer = (i: number, change: Partial<JobIssuer>) => {
    const jobIssuers = [...this.state.jobIssuers];
    jobIssuers[i] = { ...(jobIssuers[i] || { issuer: '', audience: '' }), ...change };
    this.setState({ jobIssuers });
  };

  list = () => {
    this.setState({ isLoading: true });
    listServiceKeys()
      .then((res) =>
        this.setState({ keys: (res && res.keys) || [], maxHours: (res && res.maxLifetimeHours) || this.state.maxHours })
      )
      .finally(() => this.setState({ isLoading: false }));
  };

  // mayTrust is whether the user may set the portal trust, and so make portal keys.
  mayTrust = () => checkPermission({ resource: 'portalTrust:*', action: 'update' }, '', this.props.userInfo);

  // kinds is the kinds of key that may be made here.
  kinds = () => keyKinds(!!this.state.portal, this.mayTrust(), this.state.keysOff);

  // scope is the kind of key the dialog makes: the first it may make, a
  // portal access key on a hub where allowed, else a personal one.
  scope = (): string => this.field.getValue('scope') || this.kinds()[0];

  startCreating = () => {
    this.field.resetToDefault();
    this.field.setValue('scope', this.kinds()[0]);
    this.setState({ creating: true, ownRules: [] });
    getUserList({ name: '', page: 1, pageSize: 100 }).then((res: { users?: User[] }) =>
      this.setState({ accounts: ((res && res.users) || []).filter((u) => u.service && !u.fromPortal) })
    );
  };

  create = () => {
    this.field.validate((errors: any, values: any) => {
      if (errors) {
        return;
      }
      const hours: number = values.expires || 0;
      const expiresAt = hours ? new Date(Date.now() + hours * 3600 * 1000).toISOString() : undefined;
      const allowedFrom = entries(values.allowedFrom);
      const hubLabels = entries(values.hubLabels);
      const rules = fromDrafts(this.state.ownRules);
      if (limited(this.scope()) && !(values.permissions || []).length && !rules.length) {
        Message.error('Choose a permission set, or add a rule of its own');
        return;
      }
      createServiceKey({
        name: values.name,
        scope: this.scope(),
        expiresAt,
        allowedFrom: allowedFrom.length ? allowedFrom : undefined,
        account: this.scope() === 'service' ? values.account : undefined,
        permissions: limited(this.scope()) ? values.permissions : undefined,
        rules: limited(this.scope()) && rules.length ? rules : undefined,
        hubLabels: this.state.portal && hubLabels.length ? hubLabels : undefined,
      }).then((res) => {
        if (res && res.key) {
          this.field.reset();
          this.setState({ creating: false, created: res });
          this.list();
        }
      });
    });
  };

  revoke = (record: ServiceKey) => {
    Dialog.confirm({
      content: `Revoke ${record.name}? Anything calling with this key is refused from now on.`,
      onOk: () =>
        revokeServiceKey(record.id).then((res) => {
          if (res) {
            Message.success(<Translation>Key revoked</Translation>);
            this.list();
          }
        }),
      locale: locale().Dialog,
    });
  };

  render() {
    const { Column } = Table;
    const { keys, isLoading, creating, created } = this.state;
    const { init } = this.field;
    return (
      <Fragment>
        <div className="service-keys-wrapper">
          <section>
            <ListTitle
              title="Service Keys"
              subTitle={
                this.state.portal
                  ? "Keys for scripts to manage this Global Portal's hubs or read every hub's applications. A personal access key acts as whoever made it, a service access key as its service account."
                  : 'Portal access keys let a Global Portal call this hub for whoever is signed in there. Personal and service access keys let scripts read applications, as whoever made the key or as its service account.'
              }
              extButtons={[
                <Permission request={{ resource: 'serviceKey:*', action: 'create' }} project={''}>
                  <Button type="primary" onClick={this.startCreating} disabled={this.kinds().length === 0}>
                    <Translation>New Key</Translation>
                  </Button>
                </Permission>,
              ]}
            />
          </section>

          <If condition={!!(this.state.keysOff.personalKeysOff || this.state.keysOff.serviceKeysOff)}>
            <Message type="warning" className="margin-top-20">
              {this.state.keysOff.personalKeysOff && this.state.keysOff.serviceKeysOff
                ? 'Personal and service access keys are'
                : this.state.keysOff.personalKeysOff
                  ? 'Personal access keys are'
                  : 'Service access keys are'}{' '}
              switched off here, so they are refused, made or used; machines sign in through{' '}
              <Link to="/integrations">Integrations</Link>. Portal access keys still work.
            </Message>
          </If>

          <section className="margin-top-20 service-key-list">
            <Table locale={locale().Table} dataSource={keys} loading={isLoading} primaryKey="id">
              <Column
                title={<Translation>Name</Translation>}
                dataIndex="name"
                cell={(v: string, i: number, record: ServiceKey) => (
                  <div>
                    <div className="service-key-name">{v}</div>
                    <code className="service-key-id">vsk_{record.id}_…</code>
                  </div>
                )}
              />
              <Column
                title={<Translation>Kind</Translation>}
                dataIndex="scope"
                cell={(v: string, i: number, k: ServiceKey) => (
                  <div>
                    <div>{scopeLabels[v] || v}</div>
                    {k.account && <div className="service-key-muted">as {k.account}</div>}
                  </div>
                )}
              />
              <Column
                title={<Translation>Created</Translation>}
                dataIndex="createTime"
                cell={(v: string, i: number, record: ServiceKey) => (
                  <span>
                    {momentDate(v)} <span className="service-key-muted">by {record.creator}</span>
                  </span>
                )}
              />
              <Column
                title={<Translation>Expires</Translation>}
                dataIndex="expiresAt"
                cell={(v: string) => {
                  const at = timeOf(v);
                  if (!at) {
                    return <span className="service-key-muted">Never</span>;
                  }
                  return new Date(at) < new Date() ? <StatusBadge tone="unhealthy" label="Expired" /> : momentDate(at);
                }}
              />
              <Column
                title={<Translation>Permission sets</Translation>}
                dataIndex="permissions"
                cell={(v: string[] | undefined, i: number, k: ServiceKey) =>
                  limited(k.scope) ? (
                    <div>
                      <div>{heldToText(this.state.sets, v || [], k.rules || [])}</div>
                      {this.state.portal && <div className="service-key-muted">{hubLabelsOf(k)}</div>}
                    </div>
                  ) : (
                    <span className="service-key-muted">Calls for whoever is signed in on the Global Portal</span>
                  )
                }
              />
              <Column
                title={<Translation>Allowed from</Translation>}
                dataIndex="allowedFrom"
                cell={(v?: string[]) =>
                  v && v.length ? (
                    <span>
                      {v.map((n) => (
                        <code key={n}>{n} </code>
                      ))}
                    </span>
                  ) : (
                    <span className="service-key-muted">Anywhere</span>
                  )
                }
              />
              <Column
                title={<Translation>Last used</Translation>}
                dataIndex="lastUsedAt"
                cell={(v: string, i: number, record: ServiceKey) => {
                  const at = timeOf(v);
                  return at ? (
                    <span>
                      {momentDate(at)} <span className="service-key-muted">from {record.lastUsedFrom}</span>
                    </span>
                  ) : (
                    <span className="service-key-muted">Never</span>
                  );
                }}
              />
              <Column
                title={<Translation>Actions</Translation>}
                dataIndex="id"
                cell={(v: string, i: number, record: ServiceKey) => (
                  <Permission request={{ resource: `serviceKey:${record.id}`, action: 'delete' }} project={''}>
                    <RowAction icon={<AiOutlineDelete />} label="Revoke" danger onClick={() => this.revoke(record)} />
                  </Permission>
                )}
              />
            </Table>
          </section>

          <If condition={creating}>
            <Dialog
              visible={creating}
              title={<Translation>New Service Key</Translation>}
              style={{ width: 760 }}
              onOk={this.create}
              onCancel={() => this.setState({ creating: false })}
              onClose={() => this.setState({ creating: false })}
              locale={locale().Dialog}
            >
              <Form field={this.field} labelAlign="top">
                <Form.Item label={<Translation>Kind</Translation>}>
                  <Radio.Group
                    dataSource={this.kinds().map((value) => ({ value, label: scopeLabels[value] }))}
                    {...(init('scope', { initValue: this.kinds()[0] }) as any)}
                  />
                </Form.Item>
                <If condition={this.scope() === 'service'}>
                  <Form.Item
                    label={<Translation>Service account</Translation>}
                    required
                    help={
                      this.state.accounts.length
                        ? this.state.portal
                          ? "The key acts as this account. Its roles here decide what it may do on this Global Portal, and each hub's admin grants it project roles there."
                          : 'The key acts as this account, so its roles here decide what it may do.'
                        : 'No service accounts yet. Make one on the Users page, as a new user of the service account kind.'
                    }
                  >
                    <Select
                      locale={locale().Select}
                      placeholder="Choose a service account"
                      dataSource={this.state.accounts.map((u) => ({
                        value: u.name,
                        label: u.alias ? `${u.alias} (${u.name})` : u.name,
                      }))}
                      {...init('account', { rules: [{ required: true, message: 'Choose a service account' }] })}
                    />
                  </Form.Item>
                </If>
                <Form.Item
                  label={<Translation>Name</Translation>}
                  required
                  help={
                    this.scope() === 'personal'
                      ? 'For your scripts. It acts as you, so it never does more than you may.'
                      : this.scope() === 'service'
                        ? 'For a machine, such as a CI pipeline.'
                        : 'For a Global Portal. Give it to the Global Portal when adding this hub.'
                  }
                >
                  <Input
                    placeholder={
                      this.scope() === 'personal'
                        ? 'status-dashboard'
                        : this.scope() === 'service'
                          ? 'ci-deploys'
                          : 'global-portal'
                    }
                    {...init('name', {
                      rules: [{ required: true, pattern: checkName, message: 'Lowercase letters, numbers and dashes' }],
                    })}
                  />
                </Form.Item>
                <Form.Item label={<Translation>Expires</Translation>}>
                  <Select
                    dataSource={expiryChoices(this.state.maxHours)}
                    {...init('expires', { initValue: this.state.maxHours })}
                  />
                </Form.Item>
                <If condition={limited(this.scope())}>
                  <Form.Item
                    label={<Translation>Permission sets</Translation>}
                    help="The key does what its account may and one of these sets, or its own rules, allows, no more. A custom set must exist on each VelaUX the key reaches."
                  >
                    <Select
                      locale={locale().Select}
                      mode="multiple"
                      showSearch
                      placeholder="Choose permission sets"
                      dataSource={keySetChoices(this.state.sets, this.state.portal)}
                      {...(init('permissions', { initValue: ['applications-read'] }) as any)}
                    />
                  </Form.Item>
                  <Form.Item
                    label={<Translation>More permissions</Translation>}
                    help="Anything more this key alone may do, beside its sets. They count as one more set."
                  >
                    <RulesField
                      rules={this.state.ownRules}
                      known={this.state.actions}
                      projects={this.state.projects}
                      everyProject="Every project"
                      onChange={(ownRules) => this.setState({ ownRules })}
                    />
                  </Form.Item>
                </If>
                <If condition={this.state.portal}>
                  <Form.Item
                    label={<Translation>Only hubs labelled</Translation>}
                    help="Such as env=prod. The key reaches only hubs carrying all of these, and hubs joining with its join tokens must carry them. Empty is every hub."
                  >
                    <Input placeholder="env=ci, region=eu" {...init('hubLabels')} />
                  </Form.Item>
                </If>
                <Form.Item
                  label={<Translation>Allowed from</Translation>}
                  help={
                    limited(this.scope())
                      ? 'Where your scripts run, such as 10.20.0.0/16. The key is refused from anywhere else. Empty allows any.'
                      : "The Global Portal's addresses or networks, such as 10.20.0.0/16. The key is refused from anywhere else. Empty allows any."
                  }
                >
                  <Input.TextArea rows={2} placeholder="10.20.0.0/16" {...init('allowedFrom')} />
                </Form.Item>
              </Form>
            </Dialog>
          </If>

          <If condition={!this.state.portal}>
            <section className="service-keys-trust">
              <h3>
                <Translation>Portal trust</Translation>
              </h3>
              <p className="service-key-muted">
                Who this hub believes a Global Portal is calling for. Someone signed in through the shared login
                provider is known by the verified email in their sign-in token. Someone with a local account on the
                Global Portal is known by a token the Global Portal signs, so this hub has only the Global Portal&apos;s
                word for who they are. A hub that joined with a join token set this itself; the Global Portal&apos;s
                Manage Hubs page shows the values.
              </p>
              <Form field={this.trustField} labelAlign="top" className="service-keys-trust-form">
                <Form.Item label={<Translation>Login provider (issuer)</Translation>}>
                  <Input placeholder="https://portal.example.com/dex" {...this.trustField.init('issuer')} />
                </Form.Item>
                <Form.Item label={<Translation>Portal client ID (audience)</Translation>}>
                  <Input placeholder="velaux" {...this.trustField.init('audience')} />
                </Form.Item>
                <Form.Item
                  label={<Translation>Portal key</Translation>}
                  help="The Global Portal's Ed25519 public key, base64"
                >
                  <Input placeholder="vQI9PHQC..." {...this.trustField.init('portalKey')} />
                </Form.Item>
                <Form.Item>
                  <Checkbox {...(this.trustField.init('allowNames', { valueName: 'checked' }) as any)}>
                    <Translation>
                      Let the Global Portal name users without proving who they are (development only)
                    </Translation>
                  </Checkbox>
                </Form.Item>
                <Form.Item
                  label={<Translation>Platform roles on the Global Portal&apos;s word</Translation>}
                  help="For users and service accounts the Global Portal signs for: their platform roles allow only this much through it, an admin's included, while their project roles count in full. Someone proven by the login provider always has all their roles here."
                >
                  <Radio.Group {...this.trustField.init('portalRoles', { initValue: '' })}>
                    <Radio id="portal-roles-none" value="">
                      <Translation>None</Translation>
                    </Radio>
                    <Radio id="portal-roles-view" value="view">
                      <Translation>View only</Translation>
                    </Radio>
                    <Radio id="portal-roles-all" value="all">
                      <Translation>All, admin included</Translation>
                    </Radio>
                  </Radio.Group>
                </Form.Item>
                {this.trustField.getValue('portalRoles') === 'view' && (
                  <Message type="notice" className="service-keys-trust-note">
                    Through the Global Portal, platform roles only list and view definitions, clusters, targets, addons
                    and projects, so an admin can read these but change nothing. None of them hold secrets. Anyone who
                    takes over the Global Portal could read them as any user with a platform role, but could change
                    nothing.
                  </Message>
                )}
                {this.trustField.getValue('portalRoles') === 'all' && (
                  <Message type="warning" className="service-keys-trust-note">
                    Every platform role is taken on the Global Portal&apos;s word, admin included. Anyone who takes over
                    the Global Portal can act on this hub as any user with platform roles: read its secrets, and change
                    or delete anything. Turn this on only if the Global Portal is as well protected as this hub.
                  </Message>
                )}
                <Form.Item
                  label={<Translation>Project roles from the Global Portal&apos;s groups</Translation>}
                  help="The project roles the Global Portal's groups give through this hub's group mappings. A role a group the login provider signed for gives is always taken, as are roles given by hand."
                >
                  <Radio.Group {...this.trustField.init('portalProjectRoles', { initValue: '' })}>
                    <Radio id="portal-project-roles-none" value="">
                      <Translation>None</Translation>
                    </Radio>
                    <Radio id="portal-project-roles-view" value="view">
                      <Translation>View only</Translation>
                    </Radio>
                    <Radio id="portal-project-roles-all" value="all">
                      <Translation>All</Translation>
                    </Radio>
                  </Radio.Group>
                </Form.Item>
                {this.trustField.getValue('portalProjectRoles') === 'view' && (
                  <Message type="notice" className="service-keys-trust-note">
                    Only project roles whose permissions list and view are given, so a role that reads config values or
                    changes anything is left out.
                  </Message>
                )}
                {this.trustField.getValue('portalProjectRoles') === 'all' && (
                  <Message type="warning" className="service-keys-trust-note">
                    Anyone who takes over the Global Portal can put any user in this hub&apos;s projects, with any role
                    its group mappings name.
                  </Message>
                )}
                <Form.Item
                  label={<Translation>Sign-ins taken through the Global Portal</Translation>}
                  help={
                    this.state.trust?.connectorsSetByInstall
                      ? 'Set by the install. Change it in the install values.'
                      : "The Global Portal's sign-in connectors whose users this hub takes, such as okta-eu, and local for the Global Portal's own password users. Anyone else is refused before this hub keeps any record of them, and their groups are never applied. Empty takes everyone the Global Portal signs in. Service accounts and CI jobs are not affected."
                  }
                >
                  <Select
                    mode="tag"
                    hasArrow={false}
                    locale={locale().Select}
                    placeholder="Everyone the Global Portal signs in"
                    disabled={!!this.state.trust?.connectorsSetByInstall}
                    {...this.trustField.init('allowedConnectors', { initValue: [] })}
                  />
                </Form.Item>
                <Form.Item
                  label={<Translation>Groups required through the Global Portal</Translation>}
                  help={
                    this.state.trust?.groupsSetByInstall
                      ? 'Set by the install. Change it in the install values.'
                      : "Someone the Global Portal signs in must be in one of these login provider groups, such as eu-access. Anyone else is refused before this hub keeps any record of them, and the Global Portal leaves this hub out of what they see. The Global Portal's own password users carry no groups. Empty takes anyone. Service accounts and CI jobs are not affected."
                  }
                >
                  <Select
                    mode="tag"
                    hasArrow={false}
                    locale={locale().Select}
                    placeholder="Anyone the Global Portal signs in"
                    disabled={!!this.state.trust?.groupsSetByInstall}
                    {...this.trustField.init('requiredGroups', { initValue: [] })}
                  />
                </Form.Item>
                <h4 className="service-keys-trust-sub">
                  <Translation>CI jobs through the Global Portal</Translation>
                </h4>
                <p className="service-key-muted">
                  A CI job that signs in on the Global Portal with its provider&apos;s token (GitHub Actions, GitLab)
                  can act here as one of this hub&apos;s own service accounts, with all its roles. This hub checks the
                  job&apos;s token itself against the providers below, so the Global Portal cannot fake who the job is;
                  it only says which account its rules map the job to, and only the accounts below are allowed. A job
                  from a provider not listed here acts as the Global Portal&apos;s own account of that name.
                </p>
                {this.state.jobIssuers.map((j, i) => (
                  <div className="service-keys-job-issuer" key={i}>
                    <Input
                      id={`job-issuer-${i}`}
                      aria-label="Job issuer"
                      placeholder="https://token.actions.githubusercontent.com"
                      value={j.issuer}
                      onChange={(v: string) => this.setJobIssuer(i, { issuer: v })}
                    />
                    <Input
                      id={`job-audience-${i}`}
                      aria-label="Job audience"
                      placeholder="Audience, such as velaux"
                      value={j.audience}
                      onChange={(v: string) => this.setJobIssuer(i, { audience: v })}
                    />
                    <Button
                      text
                      aria-label="Remove provider"
                      onClick={() => this.setState({ jobIssuers: this.state.jobIssuers.filter((_, k) => k !== i) })}
                    >
                      <AiOutlineDelete />
                    </Button>
                  </div>
                ))}
                <Button
                  id="add-job-issuer"
                  className="service-keys-add-issuer"
                  onClick={() => this.setJobIssuer(this.state.jobIssuers.length, {})}
                >
                  <Translation>Add CI provider</Translation>
                </Button>
                <Form.Item
                  label={<Translation>Accounts CI jobs may act as</Translation>}
                  help={
                    this.state.serviceAccounts.length
                      ? 'The Global Portal may map a job only to one of these. Each acts with its own roles here, so grant them only what a job should do. A name this hub lacks is made here as a service account with no roles.'
                      : "No service accounts yet. Type the name of the Global Portal's account to make it here with no roles, or make one on the Users page."
                  }
                >
                  <Select
                    mode="tag"
                    locale={locale().Select}
                    placeholder="Choose or type service accounts"
                    dataSource={this.state.serviceAccounts.map((u) => ({
                      value: u.name,
                      label: u.alias ? `${u.alias} (${u.name})` : u.name,
                    }))}
                    {...this.trustField.init('jobAccounts', { initValue: [] })}
                  />
                </Form.Item>
                <Permission request={{ resource: 'portalTrust:*', action: 'update' }} project={''}>
                  <Button type="primary" onClick={this.saveTrust}>
                    <Translation>Save</Translation>
                  </Button>
                </Permission>
              </Form>
            </section>
          </If>

          <If condition={!!created}>
            <Dialog
              visible={!!created}
              title={<Translation>Copy the key now</Translation>}
              style={{ width: 640 }}
              footerActions={['ok']}
              onOk={() => this.setState({ created: undefined })}
              onClose={() => this.setState({ created: undefined })}
              locale={locale().Dialog}
            >
              <p>
                This is the only time <b>{created?.name}</b> is shown. Only a hash of it is kept, so if it is lost,
                revoke it and make another.
              </p>
              <div className="service-key-secret">
                <code>{created?.key}</code>
                <CopyToClipboard text={created?.key || ''} onCopy={() => Message.success('Copied')}>
                  <Button text type="primary">
                    <AiOutlineCopy /> <Translation>Copy</Translation>
                  </Button>
                </CopyToClipboard>
              </div>
            </Dialog>
          </If>
        </div>
      </Fragment>
    );
  }
}

export default ServiceKeys;
