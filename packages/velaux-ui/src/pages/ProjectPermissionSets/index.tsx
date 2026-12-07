import { Button, Dialog, Input, Message, Radio, Select, Table } from '@alifd/next';
import React, { Component } from 'react';
import { AiOutlineDelete } from 'react-icons/ai';

import type { GrantSubject, PermissionSet, PermissionSetGrant } from '@velaux/data';
import { grant, listPermissionSets, listProjectGrants, revoke } from '../../api/permission_set';
import { If } from '../../components/If';
import { ListTitle } from '../../components/ListTitle';
import Permission from '../../components/Permission';
import { RowAction } from '../../components/RowAction';
import { Translation } from '../../components/Translation';
import { momentDate } from '../../utils/common';
import { locale } from '../../utils/locale';
import { keptInOneProject, projectLabel, ruleText, subjectLabel } from '../PermissionSets/sets';

import '../PermissionSets/index.less';

type Props = { match: { params: { projectName: string } } };

type State = {
  grants: PermissionSetGrant[];
  sets: PermissionSet[];
  isLoading: boolean;
  granting?: { set: string; kind: string; name: string };
};

const kinds = [
  { value: 'user', label: 'User' },
  { value: 'group', label: 'Group' },
  { value: 'serviceAccount', label: 'Service account' },
];

// ProjectPermissionSets is the permission sets applying in a project: its own
// grants, which its admins give and revoke, and those to every project.
class ProjectPermissionSets extends Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { grants: [], sets: [], isLoading: false };
  }

  project = () => this.props.match.params.projectName;

  componentDidMount() {
    this.list();
    listPermissionSets(this.project()).then((res) => res && this.setState({ sets: res.permissionSets || [] }));
  }

  list = () => {
    this.setState({ isLoading: true });
    listProjectGrants(this.project())
      .then((res) => this.setState({ grants: (res && res.grants) || [] }))
      .finally(() => this.setState({ isLoading: false }));
  };

  setOf = (name: string) => this.state.sets.find((s) => s.name === name);

  give = () => {
    const g = this.state.granting;
    if (!g || !g.set || !g.name.trim()) {
      return;
    }
    grant(g.set, this.project(), { kind: g.kind, name: g.name.trim() }).then((res) => {
      if (res) {
        Message.success(<Translation>Granted</Translation>);
        this.setState({ granting: undefined });
        this.list();
      }
    });
  };

  take = (g: PermissionSetGrant) => {
    Dialog.confirm({
      content: `Revoke ${this.setOf(g.set)?.alias || g.set} from ${subjectLabel(g.subject)} in ${this.project()}?`,
      onOk: () =>
        revoke(g.set, g.id, this.project()).then((res) => {
          if (res) {
            Message.success(<Translation>Grant revoked</Translation>);
            this.list();
          }
        }),
      locale: locale().Dialog,
    });
  };

  render() {
    const { grants, sets, isLoading, granting } = this.state;
    const project = this.project();
    const chosen = granting && this.setOf(granting.set);
    const { Column } = Table;
    return (
      <div className="permission-sets-wrapper">
        <ListTitle
          title="Permission Sets"
          subTitle="Permission sets granted in this project, and those granted in every project. A grant here carries only the set's rules on this project."
          extButtons={[
            <Permission
              key="grant"
              request={{ resource: `project:${project}/permissionSet:*`, action: 'grant' }}
              project={project}
            >
              <Button type="primary" onClick={() => this.setState({ granting: { set: '', kind: 'user', name: '' } })}>
                <Translation>Grant a Set</Translation>
              </Button>
            </Permission>,
          ]}
        />
        <If condition={!!granting}>
          <div className="permission-set-grant-form">
            <Select
              locale={locale().Select}
              placeholder="Choose a permission set"
              value={granting?.set || undefined}
              dataSource={sets.map((s) => ({ value: s.name, label: s.alias || s.name }))}
              onChange={(set) => granting && this.setState({ granting: { ...granting, set } })}
              style={{ width: 200 }}
            />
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
            <Button type="primary" onClick={this.give}>
              <Translation>Grant</Translation>
            </Button>
            <Button text onClick={() => this.setState({ granting: undefined })}>
              <Translation>Cancel</Translation>
            </Button>
            <If condition={!!chosen}>
              <div className="permission-set-chosen">
                {chosen?.description && <div>{chosen.description}</div>}
                {(chosen?.rules || []).filter(keptInOneProject).map((r, i) => (
                  <div key={i}>
                    <code>{r.resources.join(', ').split('{projectName}').join(project)}</code>{' '}
                    <span className="permission-set-muted">{ruleText(r)}</span>
                  </div>
                ))}
                {(chosen?.rules || []).some((r) => !keptInOneProject(r)) && (
                  <div className="permission-set-muted">
                    Its rules beyond this project apply only in a grant to every project.
                  </div>
                )}
              </div>
            </If>
          </div>
        </If>
        <section className="margin-top-20">
          <Table locale={locale().Table} dataSource={grants} loading={isLoading} primaryKey="id">
            <Column
              title={<Translation>Set</Translation>}
              dataIndex="set"
              cell={(v: string) => (
                <div>
                  <div className="permission-set-name">{this.setOf(v)?.alias || v}</div>
                  <div className="permission-set-muted">{v}</div>
                </div>
              )}
            />
            <Column
              title={<Translation>To</Translation>}
              dataIndex="subject"
              cell={(v: GrantSubject) => subjectLabel(v)}
            />
            <Column title={<Translation>In</Translation>} dataIndex="project" cell={(v: string) => projectLabel(v)} />
            <Column
              title={<Translation>Granted</Translation>}
              dataIndex="createTime"
              cell={(v: string, i: number, g: PermissionSetGrant) => (
                <span>
                  {momentDate(v)} {g.creator && <span className="permission-set-muted">by {g.creator}</span>}
                </span>
              )}
            />
            <Column
              title={<Translation>Actions</Translation>}
              dataIndex="id"
              cell={(v: string, i: number, g: PermissionSetGrant) =>
                g.project === project ? (
                  <Permission
                    request={{ resource: `project:${project}/permissionSet:*`, action: 'grant' }}
                    project={project}
                  >
                    <RowAction icon={<AiOutlineDelete />} label="Revoke" danger onClick={() => this.take(g)} />
                  </Permission>
                ) : (
                  <span className="permission-set-muted">Granted on the platform</span>
                )
              }
            />
          </Table>
        </section>
      </div>
    );
  }
}

export default ProjectPermissionSets;
