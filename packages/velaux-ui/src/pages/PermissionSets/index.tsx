import { Button, Dialog, Form, Input, Message, Radio, Select, Table } from '@alifd/next';
import React, { Component, Fragment } from 'react';
import { AiOutlineDelete, AiOutlineEdit, AiOutlinePlus } from 'react-icons/ai';

import type {
  EffectivePermissions,
  GrantSubject,
  PermissionAction,
  PermissionRule,
  PermissionSet,
  PermissionSetGrant,
} from '@velaux/data';
import {
  createPermissionSet,
  deletePermissionSet,
  effectivePermissions,
  grant,
  listGrants,
  listPermissionSets,
  revoke,
  updatePermissionSet,
} from '../../api/permission_set';
import { getProjectList } from '../../api/project';
import DrawerWithFooter from '../../components/Drawer';
import { If } from '../../components/If';
import { ListTitle } from '../../components/ListTitle';
import Permission from '../../components/Permission';
import { RowAction } from '../../components/RowAction';
import { StatusBadge } from '../../components/StatusBadge';
import { Translation } from '../../components/Translation';
import { checkName, momentDate } from '../../utils/common';
import { locale } from '../../utils/locale';
import { fromDrafts, toDraft } from '../../components/RuleEditor/rules';
import { RulesField } from '../../components/RulesField';
import { ruleChoices } from '../../components/RulesField/choices';
import type { DraftRule } from '../../components/RuleEditor/rules';
import { keptInOneProject, projectLabel, ruleText, subjectLabel } from './sets';

import './index.less';

// Editing is the set in the dialog: a new one, or one being changed.
type Editing = { name: string; alias: string; description: string; rules: DraftRule[]; isNew: boolean };

type State = {
  sets: PermissionSet[];
  isLoading: boolean;
  actions: PermissionAction[];
  projects: string[];
  // ruleProjects is the projects a rule may name, from the hubs on a portal.
  ruleProjects: string[];
  // open is the set shown in the drawer, with its grants.
  open?: PermissionSet;
  grants: PermissionSetGrant[];
  editing?: Editing;
  // granting is the grant being made in the drawer.
  granting?: { kind: string; name: string; project: string };
  // checking is the access lookup, and its answer once asked.
  checking?: { kind: string; name: string; project: string; result?: EffectivePermissions };
};

const kinds = [
  { value: 'user', label: 'User' },
  { value: 'group', label: 'Group' },
  { value: 'serviceAccount', label: 'Service account' },
];

// checkKinds is whose access may be checked: anyone a set is granted to, and
// personal and service keys, by their ID.
const checkKinds = [...kinds, { value: 'serviceKey', label: 'Key' }];

class PermissionSets extends Component<{}, State> {
  constructor(props: {}) {
    super(props);
    this.state = { sets: [], isLoading: false, actions: [], projects: [], ruleProjects: [], grants: [] };
  }

  componentDidMount() {
    this.list();
    ruleChoices().then(({ known, projects }) => this.setState({ actions: known, ruleProjects: projects }));
    getProjectList({ page: 0, pageSize: 0 }).then((res: { projects?: { name: string }[] }) =>
      this.setState({ projects: ((res && res.projects) || []).map((p) => p.name) })
    );
  }

  list = () => {
    this.setState({ isLoading: true });
    listPermissionSets()
      .then((res) => {
        const sets = (res && res.permissionSets) || [];
        const open = this.state.open && sets.find((s) => s.name === this.state.open?.name);
        this.setState({ sets, open });
      })
      .finally(() => this.setState({ isLoading: false }));
  };

  openSet = (set: PermissionSet) => {
    this.setState({ open: set, grants: [], granting: undefined });
    this.loadGrants(set.name);
  };

  loadGrants = (name: string) => {
    listGrants(name).then((res) => res && this.setState({ grants: res.grants || [] }));
  };

  startEditing = (set?: PermissionSet) => {
    this.setState({
      editing: set
        ? {
            name: set.name,
            alias: set.alias || '',
            description: set.description || '',
            rules: set.rules.map(toDraft),
            isNew: false,
          }
        : { name: '', alias: '', description: '', rules: [], isNew: true },
    });
  };

  setEditing = (change: Partial<Editing>) =>
    this.state.editing && this.setState({ editing: { ...this.state.editing, ...change } });

  save = () => {
    const e = this.state.editing;
    if (!e) {
      return;
    }
    if (!checkName.test(e.name)) {
      Message.error(<Translation>Name a set in lower case letters, digits and dashes</Translation>);
      return;
    }
    const req = { name: e.name, alias: e.alias, description: e.description, rules: fromDrafts(e.rules) };
    (e.isNew ? createPermissionSet(req) : updatePermissionSet(req)).then((res) => {
      if (res) {
        Message.success(<Translation>Permission set saved</Translation>);
        this.setState({ editing: undefined });
        this.list();
      }
    });
  };

  remove = (set: PermissionSet) => {
    Dialog.confirm({
      content: `Delete ${set.alias || set.name}?`,
      onOk: () =>
        deletePermissionSet(set.name).then((res) => {
          if (res) {
            Message.success(<Translation>Permission set deleted</Translation>);
            this.setState({ open: undefined });
            this.list();
          }
        }),
      locale: locale().Dialog,
    });
  };

  give = () => {
    const { open, granting } = this.state;
    if (!open || !granting || !granting.name.trim()) {
      return;
    }
    grant(open.name, granting.project, { kind: granting.kind, name: granting.name.trim() }).then((res) => {
      if (res) {
        Message.success(<Translation>Granted</Translation>);
        this.setState({ granting: undefined });
        this.loadGrants(open.name);
        this.list();
      }
    });
  };

  take = (g: PermissionSetGrant) => {
    Dialog.confirm({
      content: `Revoke ${this.state.open?.alias || g.set} from ${subjectLabel(g.subject)} in ${projectLabel(
        g.project
      )}?`,
      onOk: () =>
        revoke(g.set, g.id).then((res) => {
          if (res) {
            Message.success(<Translation>Grant revoked</Translation>);
            this.loadGrants(g.set);
            this.list();
          }
        }),
      locale: locale().Dialog,
    });
  };

  check = () => {
    const c = this.state.checking;
    if (!c || !c.name.trim()) {
      return;
    }
    const subject: GrantSubject = { kind: c.kind, name: c.name.trim() };
    effectivePermissions(subject, c.project || undefined).then(
      (result) => result && this.setState({ checking: { ...c, result } })
    );
  };

  // renderRules lists rules; a set's own rules say which a grant to one
  // project leaves out, resolved ones need not.
  renderRules = (rules: PermissionRule[], ofASet: boolean) => (
    <Table locale={locale().Table} dataSource={rules} hasBorder={false} size="small">
      <Table.Column
        title={<Translation>Resources</Translation>}
        dataIndex="resources"
        cell={(v: string[]) => (
          <div>
            {v.map((r) => (
              <div key={r}>
                <code>{r}</code>
              </div>
            ))}
          </div>
        )}
      />
      <Table.Column
        title={<Translation>Actions</Translation>}
        dataIndex="actions"
        cell={(v: string[], i: number, r: PermissionRule) => (
          <div>
            <div className={r.effect === 'Deny' ? 'permission-set-deny' : ''}>{ruleText(r)}</div>
            {ofASet && !keptInOneProject(r) && (
              <div className="permission-set-muted">Only in a grant to every project</div>
            )}
          </div>
        )}
      />
    </Table>
  );

  renderDrawer() {
    const { open, grants, granting, projects } = this.state;
    if (!open) {
      return null;
    }
    return (
      <DrawerWithFooter
        title={open.alias || open.name}
        width={720}
        onClose={() => this.setState({ open: undefined })}
        extButtons={[
          <Button key="close" onClick={() => this.setState({ open: undefined })}>
            <Translation>Close</Translation>
          </Button>,
        ]}
      >
        <div className="permission-set-drawer">
          <p>{open.description}</p>
          <If condition={open.builtIn}>
            <p className="permission-set-muted">Built in: it ships with VelaUX and cannot be changed.</p>
          </If>
          <h3>
            <Translation>Rules</Translation>
          </h3>
          <p className="permission-set-muted">
            <code>{'{projectName}'}</code> is the project a grant is in. A grant to one project carries only the rules
            on that project.
          </p>
          {this.renderRules(open.rules, true)}

          <div className="permission-set-grants-title">
            <h3>
              <Translation>Grants</Translation>
            </h3>
            <Permission request={{ resource: 'permissionSet:*', action: 'grant' }} project={''}>
              <Button
                size="small"
                onClick={() => this.setState({ granting: { kind: 'user', name: '', project: '*' } })}
              >
                <AiOutlinePlus /> <Translation>Grant</Translation>
              </Button>
            </Permission>
          </div>
          <If condition={!!granting}>
            <div className="permission-set-grant-form">
              <Radio.Group
                dataSource={kinds}
                value={granting?.kind}
                onChange={(kind) => granting && this.setState({ granting: { ...granting, kind: kind as string } })}
              />
              <Input
                placeholder={granting?.kind === 'group' ? 'Group, as the login provider names it' : 'Name'}
                value={granting?.name}
                onChange={(name) => granting && this.setState({ granting: { ...granting, name } })}
              />
              <Select
                locale={locale().Select}
                value={granting?.project}
                dataSource={[{ value: '*', label: 'Every project' }, ...projects.map((p) => ({ value: p, label: p }))]}
                onChange={(project) => granting && this.setState({ granting: { ...granting, project } })}
              />
              <Button type="primary" onClick={this.give}>
                <Translation>Grant</Translation>
              </Button>
              <Button text onClick={() => this.setState({ granting: undefined })}>
                <Translation>Cancel</Translation>
              </Button>
            </div>
          </If>
          <Table locale={locale().Table} dataSource={grants} primaryKey="id" hasBorder={false} size="small">
            <Table.Column
              title={<Translation>To</Translation>}
              dataIndex="subject"
              cell={(v: GrantSubject) => subjectLabel(v)}
            />
            <Table.Column
              title={<Translation>In</Translation>}
              dataIndex="project"
              cell={(v: string) => projectLabel(v)}
            />
            <Table.Column
              title={<Translation>Granted</Translation>}
              dataIndex="createTime"
              cell={(v: string, i: number, g: PermissionSetGrant) => (
                <span>
                  {momentDate(v)} {g.creator && <span className="permission-set-muted">by {g.creator}</span>}
                </span>
              )}
            />
            <Table.Column
              title={<Translation>Actions</Translation>}
              dataIndex="id"
              cell={(v: string, i: number, g: PermissionSetGrant) => (
                <Permission request={{ resource: 'permissionSet:*', action: 'grant' }} project={''}>
                  <RowAction icon={<AiOutlineDelete />} label="Revoke" danger onClick={() => this.take(g)} />
                </Permission>
              )}
            />
          </Table>
        </div>
      </DrawerWithFooter>
    );
  }

  renderEditor() {
    const { editing, actions } = this.state;
    if (!editing) {
      return null;
    }
    return (
      <Dialog
        visible
        title={<Translation>{editing.isNew ? 'New Permission Set' : 'Edit Permission Set'}</Translation>}
        style={{ width: 860 }}
        onOk={this.save}
        onCancel={() => this.setState({ editing: undefined })}
        onClose={() => this.setState({ editing: undefined })}
        locale={locale().Dialog}
      >
        <Form labelAlign="top" className="permission-set-editor">
          <div className="permission-set-editor-names">
            <Form.Item label={<Translation>Name</Translation>} required>
              <Input value={editing.name} disabled={!editing.isNew} onChange={(name) => this.setEditing({ name })} />
            </Form.Item>
            <Form.Item label={<Translation>Alias</Translation>}>
              <Input value={editing.alias} onChange={(alias) => this.setEditing({ alias })} />
            </Form.Item>
          </div>
          <Form.Item label={<Translation>Description</Translation>}>
            <Input value={editing.description} onChange={(description) => this.setEditing({ description })} />
          </Form.Item>
          <Form.Item label={<Translation>Permissions</Translation>} help="Every grant takes a change here.">
            <RulesField
              rules={editing.rules}
              known={actions}
              projects={this.state.ruleProjects}
              everyProject="The project it is granted in"
              projectsHint="Named projects apply only where the set is granted in every project."
              onChange={(rules) => this.setEditing({ rules })}
              atLeastOne
            />
          </Form.Item>
        </Form>
      </Dialog>
    );
  }

  renderCheck() {
    const { checking, projects } = this.state;
    if (!checking) {
      return null;
    }
    const result = checking.result;
    return (
      <Dialog
        visible
        title={<Translation>Check Access</Translation>}
        style={{ width: 760 }}
        footer={false}
        onClose={() => this.setState({ checking: undefined })}
        locale={locale().Dialog}
      >
        <div className="permission-set-grant-form">
          <Radio.Group
            dataSource={checkKinds}
            value={checking.kind}
            onChange={(kind) => this.setState({ checking: { ...checking, kind: kind as string, result: undefined } })}
          />
          <Input
            placeholder={checking.kind === 'serviceKey' ? 'Key ID' : 'Name'}
            value={checking.name}
            onChange={(name) => this.setState({ checking: { ...checking, name, result: undefined } })}
            onPressEnter={this.check}
          />
          <Select
            locale={locale().Select}
            value={checking.project}
            dataSource={[{ value: '', label: 'Platform only' }, ...projects.map((p) => ({ value: p, label: p }))]}
            onChange={(project) => this.setState({ checking: { ...checking, project, result: undefined } })}
            style={{ width: 200 }}
          />
          <Button type="primary" onClick={this.check}>
            <Translation>Check</Translation>
          </Button>
        </div>
        <If condition={!!result}>
          <If condition={!!result?.account}>
            <p className="margin-top-20">
              Acts as <strong>{result?.account}</strong>, held to its permission sets and own rules: a call is allowed
              where the rules below allow it and one of its sets, or its own rules, taken alone, does too.
            </p>
          </If>
          <h3 className="margin-top-20">
            <Translation>From</Translation>
          </h3>
          <div className="permission-set-sources">
            {(result?.from || []).length === 0 && <span className="permission-set-muted">Nothing applies.</span>}
            {(result?.from || []).map((f) => (
              <div key={`${f.kind}/${f.name}/${f.via}/${f.project}`}>
                <StatusBadge
                  tone={f.kind === 'role' ? 'neutral' : 'progressing'}
                  label={f.kind === 'role' ? 'Role' : 'Set'}
                />{' '}
                <strong>{f.name}</strong>{' '}
                <span className="permission-set-muted">
                  {f.via === 'direct'
                    ? 'granted directly'
                    : f.via.startsWith('group:')
                    ? `through group ${f.via.slice(6)}`
                    : `${f.via} role`}
                  {f.kind === 'permissionSet' && f.project
                    ? `, in ${f.project === '*' ? 'every project' : f.project}`
                    : ''}
                </span>
              </div>
            ))}
          </div>
          <h3 className="margin-top-20">
            <Translation>Rules</Translation>
          </h3>
          {this.renderRules(result?.rules || [], false)}
          <If condition={!!result?.keySets || !!result?.keyRules}>
            <h3 className="margin-top-20">
              <Translation>Held to</Translation>
            </h3>
            <If condition={!!result?.keyRules}>
              <div className="margin-top-10">
                <strong>Its own rules</strong> {this.renderRules(result?.keyRules || [], false)}
              </div>
            </If>
            {(result?.keySets || []).map((ks) => (
              <div key={ks.name} className="margin-top-10">
                <strong>{ks.name}</strong>{' '}
                {ks.missing ? (
                  <StatusBadge tone="unhealthy" label="Deleted, allows nothing" />
                ) : (
                  this.renderRules(ks.rules || [], false)
                )}
              </div>
            ))}
          </If>
        </If>
      </Dialog>
    );
  }

  render() {
    const { sets, isLoading } = this.state;
    const { Column } = Table;
    return (
      <Fragment>
        <div className="permission-sets-wrapper">
          <section>
            <ListTitle
              title="Permission Sets"
              subTitle="Rules defined once, granted in one project or in every project."
              extButtons={[
                <Fragment key="buttons">
                  <Permission request={{ resource: 'role:*', action: 'list' }} project={''}>
                    <Button onClick={() => this.setState({ checking: { kind: 'user', name: '', project: '' } })}>
                      <Translation>Check Access</Translation>
                    </Button>
                  </Permission>
                  <Permission request={{ resource: 'permissionSet:*', action: 'create' }} project={''}>
                    <Button type="primary" style={{ marginLeft: 8 }} onClick={() => this.startEditing()}>
                      <Translation>New Set</Translation>
                    </Button>
                  </Permission>
                </Fragment>,
              ]}
            />
          </section>
          <section className="margin-top-20">
            <Table locale={locale().Table} dataSource={sets} loading={isLoading} primaryKey="name">
              <Column
                title={<Translation>Name</Translation>}
                dataIndex="name"
                cell={(v: string, i: number, s: PermissionSet) => (
                  <div>
                    <a className="permission-set-name" onClick={() => this.openSet(s)}>
                      {s.alias || v}
                    </a>{' '}
                    {s.builtIn && <StatusBadge tone="neutral" label="Built in" />}
                    <div className="permission-set-muted">{v}</div>
                  </div>
                )}
              />
              <Column title={<Translation>Description</Translation>} dataIndex="description" />
              <Column
                title={<Translation>Rules</Translation>}
                dataIndex="rules"
                cell={(v: PermissionRule[]) => (
                  <div>
                    {v.map((r, j) => (
                      <div key={j} className="permission-set-rule-line">
                        <code>{r.resources.join(', ')}</code>{' '}
                        <span className={r.effect === 'Deny' ? 'permission-set-deny' : 'permission-set-muted'}>
                          {ruleText(r)}
                        </span>
                      </div>
                    ))}
                  </div>
                )}
              />
              <Column title={<Translation>Grants</Translation>} dataIndex="grants" cell={(v: number) => v || 0} />
              <Column
                title={<Translation>Actions</Translation>}
                dataIndex="name"
                cell={(v: string, i: number, s: PermissionSet) =>
                  s.builtIn ? (
                    <span className="permission-set-muted">Read only</span>
                  ) : (
                    <div className="permission-set-actions">
                      <Permission request={{ resource: `permissionSet:${v}`, action: 'update' }} project={''}>
                        <RowAction icon={<AiOutlineEdit />} label="Edit" onClick={() => this.startEditing(s)} />
                      </Permission>
                      <Permission request={{ resource: `permissionSet:${v}`, action: 'delete' }} project={''}>
                        <RowAction icon={<AiOutlineDelete />} label="Delete" danger onClick={() => this.remove(s)} />
                      </Permission>
                    </div>
                  )
                }
              />
            </Table>
          </section>
        </div>
        {this.renderDrawer()}
        {this.renderEditor()}
        {this.renderCheck()}
      </Fragment>
    );
  }
}

export default PermissionSets;
