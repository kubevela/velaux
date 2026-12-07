import { Table, Button, Tag, Balloon, Checkbox, Dialog, Message } from '@alifd/next';
import React, { Component, Fragment } from 'react';
import { RowAction } from '../../../../components/RowAction';
import { AiOutlineDelete } from 'react-icons/ai';

import Permission from '../../../../components/Permission';
import { Translation } from '../../../../components/Translation';
import type { ConfigDistribution, WorkflowStepStatus } from '@velaux/data';
import { momentDate } from '../../../../utils/common';
import { locale } from '../../../../utils/locale';
import './index.less';
import { deleteProjectConfigDistribution, getProjectConfigDistributions } from '../../../../api/config';
import { distributionStepReason } from '../../../../utils/configDistribution';
import { HiOutlineRefresh } from 'react-icons/hi';

type Props = {
  projectName: string;
};

type State = {
  distributions: ConfigDistribution[];
  isLoading: boolean;
};

class ConfigDistributionPage extends Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = {
      distributions: [],
      isLoading: false,
    };
  }

  componentDidMount() {
    const { projectName } = this.props;
    this.listConfigDistributions(projectName);
  }

  shouldComponentUpdate(nextProps: Props) {
    const change = nextProps.projectName !== this.props.projectName;
    if (change) {
      this.listConfigDistributions(nextProps.projectName);
    }
    return true;
  }

  listConfigDistributions = async (projectName: string) => {
    this.setState({
      isLoading: true,
    });
    getProjectConfigDistributions({ projectName })
      .then((res) => {
        this.setState({
          distributions: res && Array.isArray(res.distributions) ? res.distributions : [],
        });
      })
      .finally(() => {
        this.setState({
          isLoading: false,
        });
      });
  };

  onDelete = (record: ConfigDistribution) => {
    const { projectName } = this.props;
    let keepCopies = false;
    Dialog.confirm({
      type: 'confirm',
      title: <Translation>Delete the distribution</Translation>,
      content: (
        <div className="distribution-delete">
          <p>
            <Translation>
              Its copies of the configs are removed from the targets it lists, unless you keep them.
            </Translation>
          </p>
          <Checkbox onChange={(checked: boolean) => (keepCopies = checked)}>
            <Translation>Keep the copies in the targets</Translation>
          </Checkbox>
          <p className="distribution-delete-hint">
            <Translation>
              A kept copy no longer follows the config, and distributing it to that target again is refused until the
              copy is deleted.
            </Translation>
          </p>
        </div>
      ),
      onOk: () => {
        deleteProjectConfigDistribution(projectName, record.name, keepCopies).then((res) => {
          if (res) {
            Message.success('Distribution deleted successfully');
            this.listConfigDistributions(projectName);
          }
        });
      },
      locale: locale().Dialog,
    });
  };

  render() {
    const { projectName } = this.props;
    const columns = [
      {
        key: 'name',
        title: <Translation>Name</Translation>,
        dataIndex: 'name',
        cell: (v: string) => {
          return <span>{v}</span>;
        },
      },
      {
        key: 'configs',
        title: <Translation>Configs</Translation>,
        dataIndex: 'configs',
        cell: (v: Array<{ name: string; namespace: string }>) => {
          return (
            <div>
              {v.map((i) => {
                return (
                  <Tag>
                    {i.namespace}/{i.name}
                  </Tag>
                );
              })}
            </div>
          );
        },
      },
      {
        key: 'targets',
        title: <Translation>Targets</Translation>,
        dataIndex: 'targets',
        cell: (targets: Array<{ clusterName: string; namespace: string }>, i: number, record: ConfigDistribution) => {
          const targetStatus = new Map<string, WorkflowStepStatus>();
          record.status?.workflow?.steps?.map((step) => {
            if (step.name) {
              const target = step.name.split('-');
              if (target.length >= 3 && target[0] == 'deploy') {
                targetStatus.set(step.name.replace('deploy-', ''), step);
              }
            }
          });
          return (
            <div>
              {targets.map((t) => {
                const step = targetStatus.get(`${t.clusterName}-${t.namespace}`);
                const tag = (
                  <Tag
                    animation={true}
                    color={step?.phase === 'succeeded' ? 'green' : step?.phase === 'failed' ? 'red' : 'yellow'}
                  >
                    {t.clusterName}/{t.namespace}/{step?.phase}
                  </Tag>
                );
                if (!step?.message) {
                  return tag;
                }
                const reason = distributionStepReason(step.message);
                return (
                  <Balloon trigger={tag} align="t" closable={false}>
                    <div className="distribution-step-reason">{reason}</div>
                    {reason !== step.message && <div className="distribution-step-detail">{step.message}</div>}
                  </Balloon>
                );
              })}
            </div>
          );
        },
      },
      {
        key: 'status',
        title: <Translation>Status</Translation>,
        dataIndex: 'status.status',
        cell: (v: string) => {
          if (v == 'running') {
            return (
              <span color="#28a745">
                <Translation>Completed</Translation>
              </span>
            );
          }
          return <span>{v}</span>;
        },
      },
      {
        key: 'createdTime',
        title: <Translation>Create Time</Translation>,
        dataIndex: 'createdTime',
        cell: (v: string) => {
          return <span>{momentDate(v)}</span>;
        },
      },
      {
        key: 'operation',
        title: <Translation>Actions</Translation>,
        dataIndex: 'operation',
        cell: (v: string, i: number, record: ConfigDistribution) => {
          return (
            <Fragment>
              <Permission
                request={{
                  resource: `project:${projectName}/config:${record.name}`,
                  action: 'delete',
                }}
                project={''}
              >
                <RowAction
                  icon={<AiOutlineDelete />}
                  label="Delete"
                  danger
                  onClick={() => {
                    this.onDelete(record);
                  }}
                />
              </Permission>
            </Fragment>
          );
        },
      },
    ];

    const { Column } = Table;
    const { distributions, isLoading } = this.state;

    return (
      <Fragment>
        <div className="config-wrapper">
          <div className="summary-section-head">
            <span className="summary-section-title">
              <Translation>Config Distributions</Translation>
            </span>
            <Button
              onClick={() => {
                this.listConfigDistributions(projectName);
              }}
            >
              <HiOutlineRefresh />
            </Button>
          </div>
          <Table locale={locale().Table} dataSource={distributions} loading={isLoading}>
            {columns.map((col, key) => (
              <Column {...col} key={key} align={'left'} />
            ))}
          </Table>
        </div>
      </Fragment>
    );
  }
}

export default ConfigDistributionPage;
