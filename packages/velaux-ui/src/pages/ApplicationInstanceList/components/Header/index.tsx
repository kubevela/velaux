import { Button, Dialog, Dropdown, Menu, Message, Select } from '@alifd/next';
import { routerRedux } from 'dva/router';
import i18n from 'i18next';
import React, { Component } from 'react';
import CopyToClipboard from 'react-copy-to-clipboard';
import { AiOutlineCopy, AiOutlinePauseCircle, AiOutlinePlayCircle } from 'react-icons/ai';
import { HiOutlineRefresh } from 'react-icons/hi';
import { listApplicationServiceEndpoints } from '../../../../api/observation';

import {
  compareApplication,
  deleteApplicationEnvbinding,
  pauseApplicationEnvbinding,
  recycleApplicationEnvbinding,
  resumeApplicationEnvbinding,
} from '../../../../api/application';
import { ApplicationDiff } from '../../../../components/ApplicationDiff';
import { If } from '../../../../components/If';
import { RemoveEnvDialog } from '../../../../components/RemoveEnvDialog';
import { EnvironmentSlot, environmentSlots } from '../../../../components/EnvironmentSlot';
import Permission from '../../../../components/Permission';
import './index.less';
import { Translation } from '../../../../components';
import type {
  ApplicationCompareResponse,
  ApplicationComponent,
  ApplicationDetail,
  ApplicationStatus,
  Endpoint,
  EnvBinding,
  Target,
} from '@velaux/data';
import { locale } from '../../../../utils/locale';
import { getLink } from '../../../../utils/utils';
import { checkPermission } from '../../../../utils/permission';
import { LoginUserInfo } from '@velaux/data';
import { endpointQueryKey } from './endpoints';

export type GatewayIP = {
  ip: string;
  name: string;
  port: number;
};

type Props = {
  // For the search
  targets?: Target[];
  components?: ApplicationComponent[];
  updateQuery?: (params: { target?: string; component?: string }) => void;
  applicationStatus?: ApplicationStatus;
  applicationDetail?: ApplicationDetail;
  envName: string;
  appName: string;
  envbinding?: EnvBinding;
  // extra leads the actions, as a note on the view such as when it last loaded.
  extra?: React.ReactNode;
  refresh: () => void;
  dispatch: ({}) => void;
  userInfo?: LoginUserInfo;
};

type State = {
  showRemoveEnv?: boolean;
  recycleLoading: boolean;
  pauseLoading: boolean;
  deleteLoading: boolean;
  refreshLoading: boolean;
  showStatus: boolean;
  visibleEnvEditPlan: boolean;
  target?: string;
  component?: string;
  compare?: ApplicationCompareResponse;
  visibleApplicationDiff: boolean;
  endpoints?: Endpoint[];
  loading?: boolean;
};

class Header extends Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = {
      recycleLoading: false,
      pauseLoading: false,
      deleteLoading: false,
      refreshLoading: false,
      showStatus: false,
      visibleEnvEditPlan: false,
      visibleApplicationDiff: false,
    };
  }

  componentDidMount() {
    this.compareCurrentWithCluster(this.props.appName, this.props.envName);
    this.loadApplicationEndpoints();
  }

  componentDidUpdate(prevProps: Props) {
    if (prevProps.appName + prevProps.envName != this.props.appName + this.props.envName) {
      this.compareCurrentWithCluster(this.props.appName, this.props.envName);
    }
    const key = endpointQueryKey(this.props.applicationDetail, this.props.envbinding, this.props.envName);
    if (key && key !== endpointQueryKey(prevProps.applicationDetail, prevProps.envbinding, prevProps.envName)) {
      this.loadApplicationEndpoints();
    }
  }

  getTarget = () => {
    const { targets } = this.props;
    const { target } = this.state;
    if (targets && target) {
      const t = targets.find((item) => item.name === target);
      return t;
    }
    return;
  };
  loadApplicationEndpoints = async () => {
    const { applicationDetail, appName, envbinding } = this.props;
    const { component } = this.state;
    const target = this.getTarget();

    if (applicationDetail && applicationDetail.name && envbinding) {
      const param = {
        project: applicationDetail?.project?.name || '',
        appName: envbinding.appDeployName || appName,
        appNs: envbinding.appDeployNamespace,
        componentName: component,
        cluster: '',
        clusterNs: '',
      };
      if (target) {
        param.cluster = target.cluster?.clusterName || '';
        param.clusterNs = target.cluster?.namespace || '';
      }
      this.setState({ loading: true });
      listApplicationServiceEndpoints(param)
        .then((re) => {
          if (re && re.endpoints) {
            this.setState({ endpoints: re.endpoints });
          } else {
            this.setState({ endpoints: [] });
          }
        })
        .finally(() => {
          this.setState({ loading: false });
        });
    }
  };

  loadApplicationWorkflows = async () => {
    const { appName } = this.props;
    this.props.dispatch({
      type: 'application/getApplicationWorkflows',
      payload: { appName: appName },
    });
  };

  loadApplicationPolicies = async () => {
    const { appName } = this.props;
    this.props.dispatch({
      type: 'application/getApplicationPolicies',
      payload: { appName: appName },
    });
  };

  loadApplicationEnvbinding = async () => {
    const { appName } = this.props;
    if (appName) {
      this.props.dispatch({
        type: 'application/getApplicationEnvbinding',
        payload: { appName: appName },
      });
    }
  };

  updateEnvbindingList = () => {
    this.loadApplicationEnvbinding();
    this.loadApplicationWorkflows();
    this.loadApplicationPolicies();
  };

  compareCurrentWithCluster = (appName: string, envName: string) => {
    const { applicationStatus, applicationDetail, userInfo } = this.props;
    if (!applicationStatus) {
      this.setState({ compare: undefined });
      return;
    }
    if (
      !checkPermission(
        {
          resource: `project:${applicationDetail?.project?.name}/application:${applicationDetail?.name}`,
          action: 'compare',
        },
        applicationDetail?.project?.name,
        userInfo
      )
    ) {
      return;
    }
    compareApplication(appName, { compareLatestWithRunning: { env: envName } }).then(
      (res: ApplicationCompareResponse) => {
        this.setState({ compare: res });
      }
    );
  };

  handleTargetChange = (value: string) => {
    this.setState({ target: value }, () => {
      if (this.props.updateQuery) {
        this.props.updateQuery({ component: this.state.component, target: this.state.target });
      }
      this.loadApplicationEndpoints();
    });
  };

  handleComponentChange = (value: string) => {
    this.setState({ component: value }, () => {
      if (this.props.updateQuery) {
        this.props.updateQuery({ component: this.state.component, target: this.state.target });
      }
      this.loadApplicationEndpoints();
    });
  };

  recycleEnv = async () => {
    const { applicationDetail, envName, refresh, dispatch } = this.props;
    const sourceOfTrust = applicationDetail?.labels && applicationDetail?.labels['app.oam.dev/source-of-truth'];

    let content = 'Are you sure you want to recycle the application form this environment?';
    if (sourceOfTrust === 'from-k8s-resource') {
      content =
        'This application is synchronizing from cluster, recycling from this environment means this application will be deleted.';
    }
    Dialog.confirm({
      needWrapper: true,
      content: <span>{i18n.t(content)}</span>,
      onOk: () => {
        if (applicationDetail) {
          recycleApplicationEnvbinding({
            appName: applicationDetail.name,
            envName: envName,
          }).then((re) => {
            if (re) {
              Message.success(i18n.t('Recycle application environment success'));
              if (sourceOfTrust === 'from-k8s-resource') {
                dispatch(routerRedux.push(`/applications`));
              } else {
                refresh();
                this.loadApplicationEndpoints();
              }
            }
          });
        }
      },
      locale: locale().Dialog,
    });
  };

  // setPaused pauses or resumes the controller's reconciliation of this env's
  // Application. Pausing asks first, since nothing rolls out until a resume.
  setPaused = (paused: boolean) => {
    const { applicationDetail, envName, refresh, dispatch } = this.props;
    if (!applicationDetail) {
      return;
    }
    const apply = () => {
      this.setState({ pauseLoading: true });
      const call = paused ? pauseApplicationEnvbinding : resumeApplicationEnvbinding;
      call({ appName: applicationDetail.name, envName: envName })
        .then((re) => {
          if (re) {
            Message.success(i18n.t(paused ? 'Reconciliation paused' : 'Reconciliation resumed'));
            refresh();
            dispatch({ type: 'application/getApplicationAllStatus', payload: { appName: applicationDetail.name } });
          }
        })
        .finally(() => this.setState({ pauseLoading: false }));
    };
    if (!paused) {
      apply();
      return;
    }
    Dialog.confirm({
      content: i18n
        .t(
          'Pause reconciliation here? The controller stops applying changes, correcting drift and running the workflow in this environment until you resume.'
        )
        .toString(),
      onOk: apply,
      locale: locale().Dialog,
    });
  };

  deleteEnv = () => {
    this.setState({ showRemoveEnv: true });
  };

  removeEnv = (keepWorkflow: boolean) => {
    const { applicationDetail, envName, dispatch } = this.props;
    this.setState({ showRemoveEnv: false });
    if (applicationDetail) {
      deleteApplicationEnvbinding({ appName: applicationDetail.name, envName: envName, keepWorkflow }).then((re) => {
        if (re) {
          Message.success(i18n.t('Environment binding deleted successfully'));
          this.updateEnvbindingList();
          dispatch(routerRedux.push(`/applications/${applicationDetail.name}/config`));
        }
      });
    }
  };

  refresh = async () => {
    this.props.refresh();
    this.compareCurrentWithCluster(this.props.appName, this.props.envName);
  };

  showStatus = () => {
    this.refresh();
    this.setState({ showStatus: true });
  };

  showEditDialog = () => {
    this.setState({ visibleEnvEditPlan: true });
  };

  showApplicationDiff = () => {
    this.setState({ visibleApplicationDiff: true });
  };

  render() {
    const { appName, envName, components, applicationDetail } = this.props;
    const { recycleLoading, pauseLoading, deleteLoading, refreshLoading, compare, visibleApplicationDiff, endpoints } =
      this.state;
    const { targets, applicationStatus } = this.props;
    const targetOptions = (targets || []).map((item: Target) => ({
      label: item.alias || item.name,
      value: item.name,
    }));
    const componentOptions = (components || []).map((item: ApplicationComponent) => ({
      label: item.alias || item.name,
      value: item.name,
    }));
    const projectName = applicationDetail && applicationDetail.project?.name;
    return (
      <div>
        <EnvironmentSlot id={environmentSlots.filters}>
          {targetOptions.length > 0 && (
            <Select
              locale={locale().Select}
              mode="single"
              onChange={this.handleTargetChange}
              dataSource={targetOptions}
              label={i18n.t('Target').toString()}
              placeholder={i18n.t('All').toString()}
              hasClear
            />
          )}
          {componentOptions.length > 0 && (
            <Select
              locale={locale().Select}
              mode="single"
              onChange={this.handleComponentChange}
              dataSource={componentOptions}
              label={i18n.t('Component').toString()}
              placeholder={i18n.t('All').toString()}
              hasClear
            />
          )}
        </EnvironmentSlot>
        <EnvironmentSlot id={environmentSlots.actions}>
          {this.props.extra}
          <If condition={compare && (compare.isDiff || !!compare.error)}>
            <Button
              type="secondary"
              onClick={this.showApplicationDiff}
              title={compare?.error ? i18n.t('Could not compare with what runs').toString() : undefined}
            >
              <span className={`circle ${compare?.error ? 'circle-warning' : 'circle-failure'}`} />
              Diff
            </Button>
          </If>
          <Button
            type="secondary"
            className="environment-toolbar-icon-btn"
            loading={refreshLoading}
            title={i18n.t('Refresh').toString()}
            onClick={this.refresh}
          >
            <HiOutlineRefresh />
          </Button>

          <If condition={endpoints && endpoints.length > 0}>
            <Dropdown
              trigger={
                <Button type="secondary">
                  <Translation>Service Endpoint</Translation>
                </Button>
              }
            >
              <Menu>
                {endpoints?.map((item) => {
                  const linkURL = getLink(item);
                  if (item && !item.endpoint.inner) {
                    return (
                      <Menu.Item key={linkURL}>
                        <If condition={item.endpoint.portName}>
                          <span className="margin-right-5">{item.endpoint.portName}:</span>
                        </If>
                        <a style={{ color: '#1b58f4' }} target="_blank" href={linkURL} rel="noopener noreferrer">
                          {linkURL}
                        </a>
                      </Menu.Item>
                    );
                  }
                  return;
                })}
                {endpoints?.map((item) => {
                  const linkURL = getLink(item);
                  if (item && item.endpoint.inner) {
                    return (
                      <Menu.Item key={linkURL}>
                        <If condition={item.endpoint.portName}>
                          <span className="margin-right-5">{item.endpoint.portName}:</span>
                        </If>
                        <span>
                          {linkURL}(Inner)
                          <CopyToClipboard
                            onCopy={() => {
                              Message.success('Copied successfully');
                            }}
                            text={linkURL}
                          >
                            <AiOutlineCopy size={14} />
                          </CopyToClipboard>
                        </span>
                      </Menu.Item>
                    );
                  }
                  return;
                })}
              </Menu>
            </Dropdown>
          </If>

          <If condition={!applicationStatus || !applicationStatus.status}>
            <Permission
              request={{
                resource: `project:${projectName}/application:${applicationDetail?.name}/envBinding:${envName}`,
                action: 'delete',
              }}
              project={projectName}
            >
              <Button
                loading={deleteLoading}
                disabled={applicationDetail?.readOnly}
                className="danger-btn"
                onClick={this.deleteEnv}
              >
                <Translation>Delete</Translation>
              </Button>
            </Permission>
          </If>
          <If condition={applicationStatus && applicationStatus.status && applicationStatus.status != 'deleting'}>
            <Permission
              request={{
                resource: `project:${projectName}/application:${applicationDetail?.name}/envBinding:${envName}`,
                action: applicationStatus?.paused ? 'resume' : 'pause',
              }}
              project={projectName}
            >
              <Button
                type="secondary"
                className="environment-toolbar-icon-btn"
                loading={pauseLoading}
                disabled={applicationDetail?.readOnly}
                onClick={() => this.setPaused(!applicationStatus?.paused)}
              >
                {applicationStatus?.paused ? <AiOutlinePlayCircle /> : <AiOutlinePauseCircle />}
                <Translation>{applicationStatus?.paused ? 'Resume' : 'Pause'}</Translation>
              </Button>
            </Permission>
          </If>
          <If condition={applicationStatus && applicationStatus.status && applicationStatus.status != 'deleting'}>
            <Permission
              request={{
                resource: `project:${projectName}/application:${applicationDetail?.name}/envBinding:${envName}`,
                action: 'recycle',
              }}
              project={projectName}
            >
              <Button
                loading={recycleLoading}
                onClick={this.recycleEnv}
                disabled={applicationDetail?.readOnly}
                className="danger-btn"
              >
                <Translation>Recycle</Translation>
              </Button>
            </Permission>
          </If>
        </EnvironmentSlot>
        <If condition={visibleApplicationDiff}>
          {compare && (
            <ApplicationDiff
              id={appName + envName}
              baseName="Deployed Application"
              targetName="Latest Application Configuration"
              compare={compare}
              onClose={() => {
                this.setState({ visibleApplicationDiff: false });
              }}
            />
          )}
        </If>
        {this.state.showRemoveEnv && (
          <RemoveEnvDialog
            appName={appName}
            envName={envName}
            workflowName={this.props.envbinding?.workflow?.name}
            onRemove={this.removeEnv}
            onClose={() => this.setState({ showRemoveEnv: false })}
          />
        )}
      </div>
    );
  }
}

export default Header;
