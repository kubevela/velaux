import { connect } from 'dva';
import React from 'react';
import { isDefaultDescription, visibleLabels } from '../../../../utils/appMeta';
import { RowAction } from '../../../../components/RowAction';
import './index.less';
import { Link } from 'dva/router';
import { Menu, Dropdown, Dialog, Table, Tag, Icon } from '@alifd/next';
import moment from 'moment';
import {
  AiFillDelete,
  AiFillSetting,
  AiOutlineAppstore,
  AiOutlineDelete,
  AiOutlineEdit,
  AiOutlineMore,
} from 'react-icons/ai';

import type { ShowMode } from '../..';
import type { HubRef } from '../../../../components/AllHubs';
import { HubBadge } from '../../../../components/AllHubs';
import { If } from '../../../../components/If';
import Permission from '../../../../components/Permission';
import { Translation } from '../../../../components/Translation';
import type { ApplicationBase, ApplicationStatusSummary, Project, LoginUserInfo } from '@velaux/data';
import { CreateButton, EmptyDock } from '../EmptyDock';
import { ComponentHealth, EnvHealth, HealthBadge, WorkflowBadge } from '../AppStatus';
import { healthOf, workflowLabel } from '../AppStatus/health';
import { momentDate } from '../../../../utils/common';
import { locale } from '../../../../utils/locale';
import { checkPermission } from '../../../../utils/permission';
const { Column } = Table;

type State = {
  extendDotVisible: boolean;
  choseIndex: number;
  showLabelMode: Map<string, boolean>;
};

type Props = {
  applications?: ApplicationBase[];
  // hubOf lists applications from many hubs: each shows its hub, links to the
  // hub's own page, and offers no edit or delete.
  hubOf?: (app: ApplicationBase) => HubRef | undefined;
  userInfo?: LoginUserInfo;
  projectName?: string;
  editAppPlan: (item: ApplicationBase) => void;
  deleteAppPlan: (name: string) => void;
  setVisible: (visible: boolean) => void;
  clickLabelFilter?: (label: string) => void;
  showMode: ShowMode;
  // filtered is true when a search or filter is narrowing the list.
  filtered?: boolean;
};

@connect((store: any) => {
  return { ...store.user };
})
class CardContent extends React.Component<Props, State> {
  constructor(props: any) {
    super(props);
    const { applications } = this.props;
    let showLabelMode = new Map<string, boolean>();
    applications?.map((app) => {
      if (app.labels && Object.keys(app.labels).length > 1) {
        showLabelMode.set(app.name, true);
      } else {
        showLabelMode.set(app.name, false);
      }
    });
    this.state = {
      extendDotVisible: false,
      choseIndex: 0,
      showLabelMode: showLabelMode,
    };
  }

  onDeleteAppPlan = (name: string) => {
    this.props.deleteAppPlan(name);
  };

  onEditAppPlan = (item: ApplicationBase) => {
    this.props.editAppPlan(item);
  };

  onClickLabelFilter = (label: string) => {
    if (this.props.clickLabelFilter) {
      this.props.clickLabelFilter(label);
    }
  };

  onMoreLabels = (appName: string) => {
    let { showLabelMode } = this.state;
    let cur = showLabelMode.get(appName);
    showLabelMode.set(appName, cur ? false : true);
    this.setState({
      showLabelMode,
    });
  };

  isEditPermission = (item: ApplicationBase, button?: boolean) => {
    const { userInfo } = this.props;
    const project = item?.project?.name || this.props.projectName || '?';
    const request = { resource: `project:${project}/application:${item.name}`, action: 'update' };
    if (checkPermission(request, project, userInfo)) {
      if (button) {
        return (
          <RowAction
            icon={<AiOutlineEdit />}
            label="Edit"
            onClick={() => {
              this.onEditAppPlan(item);
            }}
          />
        );
      }
      return (
        <Menu.Item
          onClick={() => {
            this.onEditAppPlan(item);
          }}
        >
          <div className="dropdown-menu-item inline-center">
            <AiFillSetting />
            <Translation>Edit</Translation>
          </div>
        </Menu.Item>
      );
    } else {
      return null;
    }
  };

  isDeletePermission = (item: ApplicationBase, button?: boolean) => {
    const { userInfo } = this.props;
    const project = item?.project?.name || this.props.projectName || '?';
    const request = { resource: `project:${project}/application:${item.name}`, action: 'delete' };
    const onClick = () => {
      Dialog.confirm({
        type: 'confirm',
        content: <Translation>Unrecoverable after deletion, are you sure to delete it?</Translation>,
        onOk: () => {
          this.onDeleteAppPlan(item.name);
        },
        locale: locale().Dialog,
      });
    };
    if (checkPermission(request, project, userInfo)) {
      if (button) {
        return <RowAction icon={<AiOutlineDelete />} label="Remove" danger onClick={onClick} />;
      }
      return (
        <Menu.Item onClick={onClick}>
          <div className="dropdown-menu-item inline-center">
            <AiFillDelete /> <Translation>Remove</Translation>
          </div>
        </Menu.Item>
      );
    } else {
      return null;
    }
  };

  // appLink is an application's page: a route here, or a full page on its hub.
  appLink = (app: ApplicationBase, label: React.ReactNode, className?: string) => {
    const hub = this.props.hubOf?.(app);
    if (hub) {
      return (
        <a className={className} href={`/hubs/${hub.name}/applications/${app.name}/config`} title={app.name}>
          {label}
        </a>
      );
    }
    return (
      <Link className={className} to={`/applications/${app.name}/config`} title={app.name}>
        {label}
      </Link>
    );
  };

  getColumns = () => {
    const { hubOf } = this.props;
    const columns = [
      {
        key: 'name',
        title: <Translation>Name</Translation>,
        dataIndex: 'name',
        cell: (v: string, i: number, app: ApplicationBase) => (
          <span className="app-table-name">
            {this.appLink(app, v, 'app-table-nowrap')}
            {app.alias && app.alias !== v && (
              <span className="app-table-alias">
                <Translation>alias</Translation>: {app.alias}
              </span>
            )}
          </span>
        ),
      },
      ...(hubOf
        ? [
            {
              key: 'hub',
              title: <Translation>Hub</Translation>,
              dataIndex: 'name',
              cell: (v: string, i: number, app: ApplicationBase) => <HubBadge hub={hubOf(app)} />,
            },
          ]
        : []),
      {
        key: 'health',
        title: <Translation>Health</Translation>,
        dataIndex: 'status',
        cell: (v: ApplicationStatusSummary) => <HealthBadge status={v} />,
      },
      {
        key: 'workflow',
        title: <Translation>Workflow</Translation>,
        dataIndex: 'status',
        cell: (v: ApplicationStatusSummary) => (
          <span className="app-table-nowrap">{workflowLabel(v?.workflow) || '-'}</span>
        ),
      },
      {
        key: 'components',
        title: <Translation>Components</Translation>,
        dataIndex: 'status',
        cell: (v: ApplicationStatusSummary) => <ComponentHealth status={v} compact />,
      },
      {
        key: 'envs',
        title: <Translation>Environments</Translation>,
        dataIndex: 'status',
        cell: (v: ApplicationStatusSummary, i: number, app: ApplicationBase) => (
          <EnvHealth status={v} clusters={hubOf?.(app)?.envClusters} />
        ),
      },
      {
        key: 'project',
        title: <Translation>Project</Translation>,
        dataIndex: 'project',
        cell: (v: Project, i: number, app: ApplicationBase) => {
          const hub = hubOf?.(app);
          if (v && v.name && hub) {
            return (
              <a className="app-table-nowrap" href={`/hubs/${hub.name}/projects/${v.name}/summary`}>
                {v.alias || v.name}
              </a>
            );
          }
          if (v && v.name) {
            return (
              <Link className="app-table-nowrap" to={`/projects/${v.name}/summary`}>
                {v.alias || v.name}
              </Link>
            );
          } else {
            return null;
          }
        },
      },
      {
        key: 'description',
        title: <Translation>Description</Translation>,
        dataIndex: 'description',
        cell: (v: string) => {
          return <span>{isDefaultDescription(v) ? '' : v}</span>;
        },
      },

      {
        key: 'labels',
        title: <Translation>Labels</Translation>,
        dataIndex: 'labels',
        cell: (label: Record<string, string>, i: number, v: ApplicationBase) => {
          const { showLabelMode } = this.state;
          const more = showLabelMode.get(v.name);
          let displayLabels = 0;
          return (
            <div>
              <div className={more ? '' : 'table-content-label'}>
                {label &&
                  Object.keys(label)?.map((key) => {
                    if (label && visibleLabels(label).includes(key)) {
                      displayLabels++;
                      return (
                        <div>
                          <Tag
                            onClick={(e) => this.onClickLabelFilter(key + '=' + `${label[key]}`)}
                            key={`${key}=${label[key]}`}
                            style={{ margin: '2px' }}
                            color="blue"
                            size="small"
                          >{`${key}=${label[key]}`}</Tag>
                        </div>
                      );
                    }
                    return;
                  })}
              </div>
              {displayLabels > 1 && (
                <div>
                  <Tag
                    onClick={(e) => this.onMoreLabels(v.name)}
                    key={'showLabelTag'}
                    style={{ margin: '2px' }}
                    size="small"
                  >
                    <Translation>{more ? 'Hide' : 'More'}</Translation>
                    {more ? <Icon type="minus" /> : <Icon type="add" />}
                  </Tag>
                </div>
              )}
            </div>
          );
        },
      },
      {
        key: 'operation',
        title: <Translation>Actions</Translation>,
        dataIndex: 'operation',
        width: '200px',
        cell: (v: string, i: number, record: ApplicationBase) => {
          return (
            <div>
              {this.isEditPermission(record, true)}
              {this.isDeletePermission(record, true)}
            </div>
          );
        },
      },
    ];
    return hubOf ? columns.filter((c) => c.key !== 'operation') : columns;
  };

  render() {
    const { applications, setVisible, showMode, hubOf } = this.props;
    const projectName = this.props.projectName || '?';
    if ((!applications || applications.length === 0) && hubOf) {
      return (
        <EmptyDock
          filtered={this.props.filtered}
          lead="No hub has an application you can see. Each is made on its own hub."
        />
      );
    }
    if (!applications || applications.length === 0) {
      return (
        <EmptyDock
          filtered={this.props.filtered}
          create={
            <Permission
              request={{ resource: `project:${projectName}/application:*`, action: 'create' }}
              project={projectName}
            >
              <CreateButton onClick={() => setVisible(true)} />
            </Permission>
          }
        />
      );
    }
    const columns = this.getColumns();
    if (showMode == 'table') {
      return (
        <div className="app-table">
          <Table
            locale={locale().Table}
            className="customTable"
            size="medium"
            style={{ minWidth: '1200px' }}
            dataSource={applications}
            loading={false}
          >
            {columns.map((col) => (
              <Column {...col} key={col.key} align={'left'} />
            ))}
          </Table>
        </div>
      );
    }

    return (
      <div className="app-grid">
        {applications?.map((item: ApplicationBase) => {
          const { name, alias, icon, description, updateTime, readOnly, labels, project, status } = item;
          const showLabels = visibleLabels(labels);
          const shownDescription = isDefaultDescription(description) ? '' : description;
          const hub = hubOf?.(item);
          return (
            <div className={`app-card tone-${healthOf(status)}`} key={hub ? `${hub.name}/${name}` : name}>
              <div className="app-card-head">
                {this.appLink(
                  item,
                  icon && icon !== 'none' ? <img src={icon} /> : <AiOutlineAppstore />,
                  'app-card-icon'
                )}
                <div className="app-card-title">
                  {this.appLink(item, alias || name)}
                  <span className="app-card-sub">
                    {alias && alias !== name ? <span>{name}</span> : null}
                    {project?.name && <span>{project.alias || project.name}</span>}
                  </span>
                </div>
                <HealthBadge status={status} />
                {hub ? (
                  <HubBadge hub={hub} />
                ) : (
                  <Dropdown trigger={<AiOutlineMore className="app-card-more" />} align="tr br">
                    <Menu>
                      {this.isEditPermission(item)}
                      {this.isDeletePermission(item)}
                    </Menu>
                  </Dropdown>
                )}
              </div>

              {shownDescription && (
                <div className="app-card-description" title={shownDescription}>
                  {shownDescription}
                </div>
              )}

              <div className="app-card-status">
                <ComponentHealth status={status} compact />
                <WorkflowBadge status={status} />
              </div>

              {showLabels.length > 0 && (
                <div className="app-card-labels">
                  {showLabels.map((key) => (
                    <span
                      key={key}
                      className="app-card-label"
                      onClick={() => this.onClickLabelFilter(key + '=' + `${labels?.[key]}`)}
                    >{`${key}=${labels?.[key]}`}</span>
                  ))}
                </div>
              )}

              <div className="app-card-foot">
                <EnvHealth status={status} clusters={hub?.envClusters} />
                <span className="app-card-meta">
                  <If condition={readOnly}>
                    <span className="app-card-readonly">
                      <Translation>ReadOnly</Translation>
                    </span>
                  </If>
                  <span title={momentDate(updateTime)}>
                    <Translation>Updated</Translation> {updateTime && moment(updateTime).fromNow()}
                  </span>
                </span>
              </div>
            </div>
          );
        })}
      </div>
    );
  }
}

export default CardContent;
