import { Table, Message, Tag, Balloon } from '@alifd/next';
import i18n from 'i18next';
import { connect } from 'dva';
import { Link } from 'dva/router';
import _ from 'lodash';
import { AiOutlineCheckCircle, AiOutlinePieChart, AiOutlineStop } from 'react-icons/ai';
import React, { Component, Fragment } from 'react';
import { RowAction } from '../../components/RowAction';

import { getDefinitionsList, updateDefinitionStatus } from '../../api/definitions';
import Permission from '../../components/Permission';
import { RestrictionTags } from '../../components/RestrictionTags';
import { StatusBadge } from '../../components/StatusBadge';
import { Translation } from '../../components/Translation';
import type { DefinitionBase, DefinitionRestrictions, LoginUserInfo } from '@velaux/data';

// import { momentDate } from '../../utils/common';

import { locale } from '../../utils/locale';
import { getMatchParamObj } from '../../utils/utils';

import SelectSearch from './components/SelectSearch';
import { PolicyScopeTag } from '../../components/PolicyScopeTag';
import { UsageDialog } from './components/UsageDialog';

import './index.less';
import { checkPermission } from '../../utils/permission';
import { projectChanged } from '../../utils/currentProject';
import type { DefinitionPlace } from '../../utils/definitionPlace';
import { definitionPlaceQuery, definitionResource } from '../../utils/definitionPlace';
import { lifecycleOf } from '../../utils/definitionLifecycle';

type Props = {
  match: {
    params: {
      definitionType: 'component' | 'trait' | 'workflowstep' | 'policy';
    };
  };
  userInfo?: LoginUserInfo;
  currentProject?: { current: string; resolved: boolean };
};

type State = {
  definitionType: 'component' | 'trait' | 'workflowstep' | 'policy';
  list: DefinitionBase[];
  isLoading: boolean;
  searchValue: string;
  searchList: DefinitionBase[];
  // usageOf is the definition whose quota usage is shown.
  usageOf?: DefinitionBase;
};

// lifecycleTag tags a deprecated or retired definition, with what admission does
// with a new use of it on hover.
function lifecycleTag(record: DefinitionBase) {
  const l = lifecycleOf(record);
  if (!l) {
    return null;
  }
  const newUse = {
    'refused-retired': i18n.t('No new use is admitted, and Applications using it stop reconciling.'),
    refused: i18n.t('New uses are refused unless the Application sets the annotation {{annotation}}.', {
      annotation: 'app.oam.dev/allow-deprecated',
    }),
    warned: i18n.t('New uses are admitted with a warning.'),
  }[l.newUse];
  const by = l.by ? i18n.t('Left out by {{by}}.', { by: l.by }) + ' ' : '';
  return (
    <Balloon.Tooltip
      align="t"
      trigger={
        <Tag size="small" className={l.label === 'Retired' ? 'definition-retired' : 'definition-deprecated'}>
          <Translation>{l.label}</Translation>
        </Tag>
      }
    >
      {by + newUse}
    </Balloon.Tooltip>
  );
}

@connect((store: any) => {
  return { ...store.definitions, ...store.user, currentProject: store.currentProject };
})
class Definitions extends Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = {
      definitionType: this.getDefinitionType(),
      list: [],
      isLoading: false,
      searchValue: '',
      searchList: [],
    };
  }
  componentDidMount() {
    this.lisDefinitions();
  }

  componentWillReceiveProps(nextProps: Props) {
    // The list waits on the user and their permissions, which load after the page.
    if (
      nextProps.userInfo !== this.props.userInfo ||
      projectChanged(this.props.currentProject, nextProps.currentProject)
    ) {
      this.lisDefinitions(nextProps.userInfo, nextProps.currentProject);
    }
    const nextPropsParams = nextProps.match.params || {};
    if (nextPropsParams.definitionType !== this.state.definitionType) {
      this.setState(
        {
          definitionType: nextPropsParams.definitionType,
        },
        () => {
          this.lisDefinitions();
        }
      );
    }
  }

  // project is the one picked in the top bar: its own definitions are listed
  // with the global ones. Every project at once lists the global ones alone.
  project = (currentProject = this.props.currentProject) => (currentProject?.resolved ? currentProject.current : '');

  // place is where a listed definition is.
  place = (record: DefinitionBase): DefinitionPlace => ({
    project: this.project(),
    where: record.scope === 'project' ? 'project' : 'global',
  });

  lisDefinitions(userInfo = this.props.userInfo, currentProject = this.props.currentProject) {
    const { definitionType } = this.state;
    if (!definitionType) {
      return;
    }
    const project = this.project(currentProject);
    const resource = project ? `project:${project}/definition:*` : 'definition:*';
    if (!checkPermission({ resource, action: 'list' }, project, userInfo)) {
      return;
    }
    const params = {
      project,
      definitionType,
      queryAll: true,
    };
    this.setState({ isLoading: true });
    getDefinitionsList(params)
      .then((res) => {
        if (res) {
          this.setState({
            list: (res && res.definitions) || [],
            searchList: [],
            searchValue: '',
          });
        } else {
          this.setState({
            list: [],
            searchList: [],
            searchValue: '',
          });
        }
      })
      .finally(() => {
        this.setState({ isLoading: false });
      });
  }

  getDefinitionType = () => {
    return getMatchParamObj(this.props.match, 'definitionType');
  };

  onChangeStatus = (record: DefinitionBase) => {
    const { definitionType } = this.state;
    const { status, name } = record;
    if (status === 'enable') {
      updateDefinitionStatus({ ...this.place(record), name, hiddenInUI: true, type: definitionType })
        .then((res) => {
          if (res) {
            Message.success(<Translation>Update definition status success</Translation>);
            this.lisDefinitions();
          }
        })
        .catch();
    } else {
      updateDefinitionStatus({ ...this.place(record), name, hiddenInUI: false, type: definitionType })
        .then((res) => {
          if (res) {
            Message.success(<Translation>Update definition status success</Translation>);
            this.lisDefinitions();
          }
        })
        .catch();
    }
  };

  handleChangName = (value: string) => {
    const { list } = this.state;
    const newList: DefinitionBase[] = list.filter((item) => {
      return [item.name, item.type].some((n) => n && n.search(value) != -1);
    });
    this.setState({
      searchValue: value,
      searchList: newList,
    });
  };

  getDataSource = () => {
    const { list, searchValue, searchList = [] } = this.state;
    if (!searchValue && searchList.length === 0) {
      return list;
    } else {
      return searchList;
    }
  };

  render() {
    const { definitionType, isLoading, searchValue, usageOf } = this.state;
    const columns = [
      {
        key: 'name',
        title: <Translation>Name</Translation>,
        dataIndex: 'name',
        cell: (v: string, i: number, record: DefinitionBase) => {
          return (
            <span className="definition-name">
              <Link to={`/definitions/${definitionType}/${v}/doc${definitionPlaceQuery(this.place(record))}`}>
                {record.type || v}
              </Link>
              {lifecycleTag(record)}
              {record.currentLine && (
                <Tag size="small" className="definition-current">
                  <Translation>Current</Translation>
                </Tag>
              )}
              {record.abstract && (
                <Tag size="small" className="definition-abstract">
                  <Translation>Abstract</Translation>
                </Tag>
              )}
              {record.extends && (
                <span className="definition-extends">
                  <Translation>extends</Translation> {record.extends}
                </span>
              )}
              {record.policyScope && <PolicyScopeTag scope={record.policyScope} />}
              {record.policy?.global && (
                // A global policy applies to every Application in its namespace, in priority order.
                <Balloon.Tooltip
                  align="t"
                  trigger={
                    <Tag size="small" className="definition-tag-help">
                      <Translation>Global</Translation>
                    </Tag>
                  }
                >
                  {i18n.t('Applied to every Application in its namespace')} ({i18n.t('priority')}{' '}
                  {record.policy.priority || 0})
                </Balloon.Tooltip>
              )}
            </span>
          );
        },
      },
      {
        key: 'where',
        title: <Translation>Where</Translation>,
        dataIndex: 'scope',
        cell: (v: string, i: number, record: DefinitionBase) => (
          <span>
            <StatusBadge
              tone={v === 'project' ? 'progressing' : 'neutral'}
              label={v === 'project' ? 'Project' : 'Global'}
            />
            {record.overridden && (
              <span className="definition-overridden">
                <Translation>{"overridden by the project's"}</Translation>
              </span>
            )}
          </span>
        ),
      },
      {
        key: 'status',
        title: <Translation>Status</Translation>,
        dataIndex: 'status',
        cell: (v: string) => {
          const enumStatusList = [
            { name: 'enable', color: 'enableStatus', status: 'Enabled' },
            { name: 'disable', color: 'disableStatus', status: 'Disabled' },
          ];
          const findStatus = _.find(enumStatusList, (item) => {
            return item.name === v;
          });
          return findStatus ? (
            <StatusBadge tone={findStatus.name === 'enable' ? 'healthy' : 'neutral'} label={findStatus.status} />
          ) : null;
        },
      },
      {
        key: 'restrictions',
        title: <Translation>Restrictions</Translation>,
        dataIndex: 'restrictions',
        cell: (v?: DefinitionRestrictions) => <RestrictionTags restrictions={v} />,
      },
      // {
      //   key: 'createTime',
      //   title: <Translation>Create Time</Translation>,
      //   dataIndex: 'createdTime',
      //   cell: (v: string) => {
      //     return <span>{momentDate(v)}</span>;
      //   },
      // },
      {
        key: 'operation',
        title: <Translation>Actions</Translation>,
        dataIndex: 'operation',
        cell: (v: string, i: number, record: DefinitionBase) => {
          return (
            <Fragment>
              <Permission
                request={{
                  resource: definitionResource(this.place(record), record.name),
                  action: 'update',
                }}
                project={this.place(record).where === 'project' ? this.project() : ''}
              >
                <RowAction
                  icon={record.status === 'enable' ? <AiOutlineStop /> : <AiOutlineCheckCircle />}
                  label={record.status === 'enable' ? 'Disable' : 'Enable'}
                  danger={record.status === 'enable'}
                  onClick={() => this.onChangeStatus(record)}
                />
              </Permission>
              {(definitionType === 'component' || definitionType === 'trait') &&
                (record.restrictions?.quota || []).length > 0 && (
                  <Permission
                    request={{ resource: definitionResource(this.place(record), record.name), action: 'detail' }}
                    project={this.place(record).where === 'project' ? this.project() : ''}
                  >
                    <RowAction
                      icon={<AiOutlinePieChart />}
                      label="Usage"
                      onClick={() => this.setState({ usageOf: record })}
                    />
                  </Permission>
                )}
            </Fragment>
          );
        },
      },
    ];

    const { Column } = Table;
    return (
      <div className="definitions-list-content">
        <SelectSearch
          searchValue={searchValue}
          handleChangName={(value: string) => {
            this.handleChangName(value);
          }}
        />
        <Table
          id="definitionTable"
          locale={locale().Table}
          dataSource={this.getDataSource()}
          loading={isLoading}
          fixedHeader={true}
          maxBodyHeight={'calc(100vh - 100px)'}
          className="margin-16"
        >
          {columns.map((col, key) => (
            <Column {...col} key={key} align={'left'} />
          ))}
        </Table>
        {usageOf && (definitionType === 'component' || definitionType === 'trait') && (
          <UsageDialog
            definition={usageOf}
            definitionType={definitionType}
            place={this.place(usageOf)}
            onClose={() => this.setState({ usageOf: undefined })}
          />
        )}
      </div>
    );
  }
}

export default Definitions;
