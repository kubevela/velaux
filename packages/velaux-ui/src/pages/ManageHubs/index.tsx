import { Balloon, Button, Dialog, Field, Form, Input, Message, Select, Table } from '@alifd/next';
import React, { Component } from 'react';
import CopyToClipboard from 'react-copy-to-clipboard';
import { AiOutlineCopy, AiOutlineDelete, AiOutlineEdit } from 'react-icons/ai';

import type { Hub, JoinToken, PortalTrust } from '@velaux/data';
import {
  createHub,
  createJoinToken,
  deleteHub,
  getHubSettings,
  listHubs,
  trustForHubs,
  updateHub,
  updateHubSettings,
} from '../../api/hub';
import { If } from '../../components/If';
import i18n from '../../i18n';
import { ListTitle } from '../../components/ListTitle';
import Permission from '../../components/Permission';
import { RowAction } from '../../components/RowAction';
import { StatusBadge } from '../../components/StatusBadge';
import { Translation } from '../../components/Translation';
import { checkName, momentDate } from '../../utils/common';
import { labelPairs, parseLabels } from '../../utils/hubReads';
import { locale } from '../../utils/locale';

import './index.less';

type State = {
  hubs: Hub[];
  isLoading: boolean;
  // groupBy is the label key the portal groups hubs by; empty groups none.
  groupBy: string;
  // editing is the hub being changed, or true while adding one.
  editing?: Hub | true;
  // joinToken is a token just made, shown once.
  joinToken?: JoinToken;
  // trust is what each hub's portal trust should hold for this portal.
  trust?: PortalTrust;
};

// Copyable is a value with a button that copies it.
const Copyable = ({ value }: { value: string }) => (
  <div className="manage-hubs-copyable">
    <code>{value}</code>
    <CopyToClipboard text={value} onCopy={() => Message.success('Copied')}>
      <Button text type="primary" aria-label="Copy">
        <AiOutlineCopy />
      </Button>
    </CopyToClipboard>
  </div>
);

// ManageHubs is where a portal's admin adds, changes and removes its hubs.
class ManageHubs extends Component<{}, State> {
  field: Field;

  constructor(props: {}) {
    super(props);
    this.state = { hubs: [], isLoading: false, groupBy: '' };
    this.field = new Field(this);
  }

  componentDidMount() {
    this.list();
    getHubSettings().then((s) => this.setState({ groupBy: s.groupBy }));
    trustForHubs().then((trust) => trust && this.setState({ trust }));
  }

  makeJoinToken = () => {
    createJoinToken().then((joinToken) => joinToken && this.setState({ joinToken }));
  };

  // pairs is every key=value label the hubs hold, to suggest while editing.
  pairs = () => Array.from(new Set(this.state.hubs.flatMap((h) => labelPairs(h.labels)))).sort();

  // keys is every label key the hubs hold, and the one hubs group by.
  keys = () =>
    Array.from(
      new Set([...this.state.hubs.flatMap((h) => Object.keys(h.labels || {})), this.state.groupBy].filter(Boolean))
    ).sort();

  setGroupBy = (groupBy: string) => {
    updateHubSettings({ groupBy }).then((res) => {
      if (res) {
        this.setState({ groupBy: res.groupBy });
        Message.success(<Translation>Hub grouping saved</Translation>);
      }
    });
  };

  list = () => {
    this.setState({ isLoading: true });
    listHubs()
      .then((res) => this.setState({ hubs: (res && res.hubs) || [] }))
      .finally(() => this.setState({ isLoading: false }));
  };

  open = (hub?: Hub) => {
    this.field.reset();
    if (hub) {
      this.field.setValues({
        name: hub.name,
        alias: hub.alias,
        labels: labelPairs(hub.labels),
        url: hub.url,
        caBundle: hub.caBundle,
      });
    }
    this.setState({ editing: hub || true });
  };

  close = () => this.setState({ editing: undefined });

  save = () => {
    const { editing } = this.state;
    const adding = editing === true;
    this.field.validate((errors: any, values: any) => {
      if (errors) {
        return;
      }
      const params = {
        alias: values.alias,
        labels: parseLabels(values.labels || []),
        url: values.url,
        caBundle: values.caBundle,
        key: values.key || undefined,
      };
      const done = adding
        ? createHub({ ...params, name: values.name, key: values.key })
        : updateHub(values.name, params);
      done.then((res) => {
        if (res) {
          Message.success(<Translation>{adding ? 'Hub added' : 'Hub saved'}</Translation>);
          this.close();
          this.list();
        }
      });
    });
  };

  remove = (hub: Hub) => {
    Dialog.confirm({
      content: `Remove ${
        hub.alias || hub.name
      }? The Global Portal stops serving it and forgets its key. The hub itself is untouched; revoke the key there too.`,
      onOk: () =>
        deleteHub(hub.name).then((res) => {
          if (res) {
            Message.success(<Translation>Hub removed</Translation>);
            this.list();
          }
        }),
      locale: locale().Dialog,
    });
  };

  render() {
    const { Column } = Table;
    const { hubs, isLoading, editing } = this.state;
    const adding = editing === true;
    const { init } = this.field;
    return (
      <div className="manage-hubs">
        <ListTitle
          title="Manage Hubs"
          subTitle="Each hub is a VelaUX the Global Portal calls with a portal access key minted on that hub, proving to it who is signed in here."
          extButtons={[
            <Permission request={{ resource: 'hub:*', action: 'create' }} project={''} key="add">
              <Button type="primary" onClick={() => this.open()}>
                <Translation>Add Hub</Translation>
              </Button>
            </Permission>,
          ]}
        />

        <div className="manage-hubs-settings">
          <Permission request={{ resource: 'hub:*', action: 'join' }} project={''}>
            <Button onClick={this.makeJoinToken}>
              <Translation>Join Token</Translation>
            </Button>
          </Permission>
          <Permission request={{ resource: 'hub:*', action: 'update' }} project={''}>
            <Select
              locale={locale().Select}
              label={i18n.t('Group hubs by').toString()}
              placeholder={i18n.t('No grouping').toString()}
              hasClear
              showSearch
              value={this.state.groupBy || undefined}
              onChange={(v: string) => this.setGroupBy(v || '')}
              dataSource={this.keys()}
              className="manage-hubs-group"
              style={{ width: 280 }}
            />
          </Permission>
        </div>

        <If condition={!!this.state.trust}>
          <details className="manage-hubs-trust">
            <summary>
              <Translation>What each hub should trust</Translation>
            </summary>
            <p className="manage-hubs-muted">
              On each hub: Admin, Service Keys, Portal trust. A hub that joins with a join token sets this itself.
            </p>
            <dl>
              <dt>
                <Translation>Portal key</Translation>
              </dt>
              <dd>
                <Copyable value={this.state.trust?.portalKey || ''} />
              </dd>
              <dt>
                <Translation>Login provider (issuer)</Translation>
              </dt>
              <dd>
                {this.state.trust?.issuer ? (
                  <Copyable value={this.state.trust.issuer} />
                ) : (
                  <span className="manage-hubs-muted">
                    None: people sign in here with local accounts, which hubs know by the Global Portal&apos;s key
                  </span>
                )}
              </dd>
              <If condition={!!this.state.trust?.audience}>
                <dt>
                  <Translation>Portal client ID (audience)</Translation>
                </dt>
                <dd>
                  <Copyable value={this.state.trust?.audience || ''} />
                </dd>
              </If>
            </dl>
          </details>
        </If>

        <section className="margin-top-20">
          <Table locale={locale().Table} dataSource={hubs} loading={isLoading} primaryKey="name">
            <Column
              title={<Translation>Hub</Translation>}
              dataIndex="name"
              cell={(v: string, i: number, h: Hub) => (
                <div>
                  <div className="manage-hubs-name">{h.alias || v}</div>
                  {h.alias && <code className="manage-hubs-muted">/hubs/{v}</code>}
                </div>
              )}
            />
            <Column
              title={<Translation>Labels</Translation>}
              dataIndex="labels"
              cell={(v: Record<string, string>) => (
                <div className="manage-hubs-labels">
                  {labelPairs(v).map((l) => (
                    <code key={l}>{l}</code>
                  ))}
                </div>
              )}
            />
            <Column title={<Translation>URL</Translation>} dataIndex="url" cell={(v: string) => <code>{v}</code>} />
            <Column
              title={<Translation>CA bundle</Translation>}
              dataIndex="caBundle"
              cell={(v: string) => <span className="manage-hubs-muted">{v ? 'Own CA' : 'System'}</span>}
            />
            <Column
              title={<Translation>Trust</Translation>}
              dataIndex="trustIssues"
              cell={(issues: string[] | undefined, i: number, h: Hub) => {
                if (issues && issues.length > 0) {
                  return (
                    <Balloon
                      closable={false}
                      triggerType="hover"
                      align="t"
                      popupClassName="manage-hubs-trust-popup"
                      trigger={
                        <span className="manage-hubs-trust-trigger" tabIndex={0}>
                          <StatusBadge tone="suspended" label={`Needs fixing (${issues.length})`} />
                        </span>
                      }
                    >
                      <div className="manage-hubs-trust-issues">
                        <strong>
                          <Translation>This hub</Translation>
                        </strong>
                        <ul>
                          {issues.map((issue) => (
                            <li key={issue}>{issue}</li>
                          ))}
                        </ul>
                        <span className="manage-hubs-muted">
                          Fix it on the hub: Service Keys, Portal trust. The values are under What each hub should
                          trust, above.
                        </span>
                      </div>
                    </Balloon>
                  );
                }
                if (h.trustChecked) {
                  return <span className="manage-hubs-muted">As needed</span>;
                }
                if (h.health?.reachable) {
                  return (
                    <span className="manage-hubs-muted" title="This hub's VelaUX is too old to say what it trusts">
                      Not told
                    </span>
                  );
                }
                return <span className="manage-hubs-muted">Not known yet</span>;
              }}
            />
            <Column
              title={<Translation>Required groups</Translation>}
              dataIndex="requiredGroups"
              cell={(groups: string[] | undefined) =>
                groups && groups.length > 0 ? (
                  <span title="Someone signed in here must be in one of these groups to enter the hub">
                    {groups.join(', ')}
                  </span>
                ) : (
                  <span className="manage-hubs-muted">Anyone</span>
                )
              }
            />
            <Column
              title={<Translation>Key ends</Translation>}
              dataIndex="keyExpiresAt"
              cell={(v: string | undefined, i: number, h: Hub) => {
                if (v) {
                  return <span title="The Global Portal replaces the key before it ends">{momentDate(v)}</span>;
                }
                if (h.keyNeverEnds) {
                  return (
                    <span className="manage-hubs-muted" title="Made before keys had an end; mint a new key on the hub">
                      Never: replace it
                    </span>
                  );
                }
                return <span className="manage-hubs-muted">Not known yet</span>;
              }}
            />
            <Column
              title={<Translation>Added</Translation>}
              dataIndex="createTime"
              cell={(v: string) => momentDate(v)}
            />
            <Column
              title={<Translation>Actions</Translation>}
              dataIndex="name"
              cell={(v: string, i: number, h: Hub) => (
                <div className="manage-hubs-actions">
                  <Permission request={{ resource: `hub:${v}`, action: 'update' }} project={''}>
                    <RowAction icon={<AiOutlineEdit />} label="Edit" onClick={() => this.open(h)} />
                  </Permission>
                  <Permission request={{ resource: `hub:${v}`, action: 'delete' }} project={''}>
                    <RowAction icon={<AiOutlineDelete />} label="Remove" danger onClick={() => this.remove(h)} />
                  </Permission>
                </div>
              )}
            />
          </Table>
        </section>

        <If condition={!!this.state.joinToken}>
          <Dialog
            visible={!!this.state.joinToken}
            title={<Translation>Join token</Translation>}
            style={{ width: 720 }}
            footerActions={['ok']}
            onOk={() => this.setState({ joinToken: undefined })}
            onClose={() => this.setState({ joinToken: undefined })}
            locale={locale().Dialog}
          >
            <p>
              One hub may join with this token, until {momentDate(this.state.joinToken?.expiresAt)}. It is shown only
              now. The hub makes its own portal access key and trusts this Global Portal&apos;s key, so there is nothing
              else to copy.
            </p>
            <Copyable value={this.state.joinToken?.token || ''} />
            <p className="margin-top-20">On the hub&apos;s cluster:</p>
            <pre className="manage-hubs-example">{`kubectl -n vela-system create secret generic velaux-join \
  --from-literal=token=${this.state.joinToken?.token || ''}
vela addon enable velaux \
  portal.url=${window.location.origin} \
  portal.joinTokenSecret=velaux-join \
  portal.hubName=<name> portal.hubURL=https://<hub's VelaUX>`}</pre>
          </Dialog>
        </If>

        <If condition={!!editing}>
          <Dialog
            visible={!!editing}
            title={<Translation>{adding ? 'Add Hub' : 'Edit Hub'}</Translation>}
            style={{ width: 600 }}
            onOk={this.save}
            onCancel={this.close}
            onClose={this.close}
            locale={locale().Dialog}
          >
            <Form field={this.field} labelAlign="top">
              <Form.Item
                label={<Translation>Name</Translation>}
                required
                help="Its address in the portal: /hubs/<name>"
              >
                <Input
                  disabled={!adding}
                  placeholder="eu-west"
                  {...init('name', {
                    rules: [{ required: true, pattern: checkName, message: 'Lowercase letters, numbers and dashes' }],
                  })}
                />
              </Form.Item>
              <Form.Item label={<Translation>Alias</Translation>}>
                <Input placeholder="EU West" {...init('alias')} />
              </Form.Item>
              <Form.Item
                label={<Translation>Labels</Translation>}
                help="key=value, such as region=eu-west-1 or env=prod. Hubs are grouped and filtered by these."
              >
                <Select
                  mode="tag"
                  showSearch
                  hasClear
                  placeholder="region=eu-west-1"
                  dataSource={this.pairs()}
                  locale={locale().Select}
                  {...init('labels', {
                    rules: [
                      {
                        validator: (rule: any, value: string[], callback: (err?: string) => void) =>
                          callback(
                            parseLabels(value || []) ? undefined : 'Each label is key=value, in Kubernetes label syntax'
                          ),
                      },
                    ],
                  })}
                />
              </Form.Item>
              <Form.Item
                label={<Translation>URL</Translation>}
                required
                help="Where the hub's VelaUX is served, with no path"
              >
                <Input
                  placeholder="https://velaux.eu.example.com"
                  {...init('url', {
                    rules: [
                      {
                        required: true,
                        pattern: /^(https:\/\/[^/]+|http:\/\/(localhost|127\.0\.0\.1|\[::1\])(:\d+)?)\/?$/,
                        message: 'An https address with no path (http only for localhost)',
                      },
                    ],
                  })}
                />
              </Form.Item>
              <Form.Item
                label={<Translation>Service key</Translation>}
                required={adding}
                help={adding ? 'Minted on the hub, under Admin, Service Keys' : 'Leave empty to keep the key it has'}
              >
                <Input.Password
                  placeholder="vsk_..."
                  {...init('key', {
                    rules: adding
                      ? [{ required: true, pattern: /^vsk_/, message: 'A service key from that hub (vsk_...)' }]
                      : [{ pattern: /^(vsk_.*)?$/, message: 'A service key from that hub (vsk_...)' }],
                  })}
                />
              </Form.Item>
              <Form.Item
                label={<Translation>CA bundle</Translation>}
                help="Only if the hub's certificate isn't signed by a CA this Global Portal trusts"
              >
                <Input.TextArea rows={3} placeholder="-----BEGIN CERTIFICATE-----" {...init('caBundle')} />
              </Form.Item>
            </Form>
          </Dialog>
        </If>
      </div>
    );
  }
}

export default ManageHubs;
