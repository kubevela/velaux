import { Table, Button, Pagination, Message, Dialog } from '@alifd/next';
import React, { Component, Fragment } from 'react';
import { RowAction } from '../../components/RowAction';
import { AiOutlineCheckCircle, AiOutlineDelete, AiOutlineEdit, AiOutlineKey, AiOutlineStop } from 'react-icons/ai';

import { getLoginType } from '../../api/authentication';
import { getRoleList } from '../../api/roles';
import { getUserList, deleteUser, changeUserDisable, changeUserEnable } from '../../api/users';
import { If } from '../../components/If';
import { ListTitle } from '../../components/ListTitle';
import { Chip } from '../../components/ResourceCard';
import Permission from '../../components/Permission';
import { StatusBadge } from '../../components/StatusBadge';
import { Translation } from '../../components/Translation';
import i18n from '../../i18n';
import type { CallLimit, NameAlias, RolesBase, User } from '@velaux/data';
import { momentDate } from '../../utils/common';
import { locale } from '../../utils/locale';

import CreateUser from './components/CreateUser';
import ResetPassword from './components/ResetPassword';
import { userGroups } from '../PlatformSetting/components/Scim/scim';
import SelectSearch from './components/SelectSearch';

import './index.less';

type Props = {};

type State = {
  name: string;
  email: string;
  alias: string;
  page: number;
  pageSize: number;
  isLoading: boolean;
  dataSource: [];
  total: number;
  isUserDialogVisible: boolean;
  isEditUser: boolean;
  editUser: User;
  rolesList: RolesBase[];
  isResetPassword: boolean;
  isResetPasswordDialog: boolean;
  // dex is whether users sign in through Dex, which owns their passwords.
  dex: boolean;
};

class Users extends Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = {
      isUserDialogVisible: false,
      dex: false,
      name: '',
      email: '',
      alias: '',
      page: 1,
      pageSize: 10,
      isLoading: false,
      total: 0,
      dataSource: [],
      rolesList: [],
      isEditUser: false,
      isResetPassword: false,
      isResetPasswordDialog: false,
      editUser: {
        name: '',
        email: '',
        disabled: false,
      },
    };
  }

  componentDidMount() {
    this.listUser();
    this.listRoles();
    // Unknown, the action stays offered; in Dex mode the server refuses it.
    getLoginType()
      .then((res: { loginType?: string }) => {
        this.setState({ dex: res?.loginType === 'dex' });
      })
      .catch(() => {});
  }

  listUser = async () => {
    const { name, alias, email, page, pageSize } = this.state;
    const params = {
      name,
      email,
      alias,
      page,
      pageSize,
    };
    this.setState({ isLoading: true });
    getUserList(params)
      .then((res) => {
        if (res) {
          this.setState({
            dataSource: res.users || [],
            total: res.total,
          });
        }
      })
      .finally(() => {
        this.setState({
          isLoading: false,
        });
      });
  };

  listRoles = async () => {
    getRoleList({}).then((res) => {
      this.setState({
        rolesList: (res && res.roles) || [],
      });
    });
  };

  handleChangName = (e: string) => {
    this.setState(
      {
        name: e,
      },
      () => {
        this.listUser();
      }
    );
  };

  handleChangAlias(e: string) {
    this.setState(
      {
        alias: e,
      },
      () => {
        this.listUser();
      }
    );
  }

  handleChangEmail(e: string) {
    this.setState(
      {
        email: e,
      },
      () => {
        this.listUser();
      }
    );
  }

  onEdit = (record: User) => {
    this.onEditUser(record);
  };

  onResetPassword = (record: User) => {
    this.onEditResetPasswordUser(record);
  };

  onCreate = () => {
    this.setState({
      isUserDialogVisible: false,
    });
    this.listUser();
  };

  onResetPassWord = () => {
    this.setState({
      isResetPasswordDialog: false,
    });
    this.listUser();
  };

  onChangeStatus = (record: User) => {
    const { disabled, name } = record;
    if (disabled) {
      changeUserEnable({ name })
        .then((res) => {
          if (res) {
            Message.success(<Translation>Update user status success</Translation>);
            this.listUser();
          }
        })
        .catch();
    } else {
      changeUserDisable({ name })
        .then((res) => {
          if (res) {
            Message.success(<Translation>Update user status success</Translation>);
            this.listUser();
          }
        })
        .catch();
    }
  };

  onDelete = (record: User) => {
    Dialog.confirm({
      content: 'Are you sure you want to delete the user',
      onOk: () => {
        const { name } = record;
        if (name) {
          deleteUser({ name })
            .then((res) => {
              if (res) {
                Message.success(<Translation>Delete user success</Translation>);
                this.listUser();
              }
            })
            .catch();
        }
      },
      locale: locale().Dialog,
    });
  };

  onClose = () => {
    this.setState({
      isUserDialogVisible: false,
    });
  };

  onResetPassWordClose = () => {
    this.setState({
      isResetPasswordDialog: false,
    });
  };

  onEditUser = (editUser: User) => {
    this.setState({
      editUser: editUser,
      isEditUser: true,
      isUserDialogVisible: true,
    });
  };

  onEditResetPasswordUser = (editUser: User) => {
    this.setState({
      editUser: editUser,
      isResetPasswordDialog: true,
      isResetPassword: true,
    });
  };

  handleClickCreate = () => {
    this.setState({
      isUserDialogVisible: true,
      isEditUser: false,
    });
  };

  handleChange = (page: number) => {
    this.setState(
      {
        page,
      },
      () => {
        this.listUser();
      }
    );
  };

  render() {
    const { Column } = Table;
    const columns = [
      {
        key: 'name',
        title: <Translation>Name</Translation>,
        dataIndex: 'name',
        cell: (v: string, i: number, record: User) => (
          <span>
            {record.alias ? (
              <span className="user-name">
                {record.alias}
                <span className="user-id">{v}</span>
              </span>
            ) : (
              v
            )}
            {record.service && (
              <span style={{ marginLeft: 8 }}>
                <StatusBadge
                  tone="neutral"
                  label={
                    record.fromPortal
                      ? 'Service account, Global Portal'
                      : record.installed
                        ? 'Service account, set by the install'
                        : 'Service account'
                  }
                  title={
                    record.fromPortal
                      ? i18n
                          .t(
                            "Made for the Global Portal's service account of this name. Grant it project roles to let its keys work here."
                          )
                          .toString()
                      : record.installed
                        ? i18n
                            .t(
                              "Made by the install for its token integrations. Disabling it here holds; to remove it, drop it from the install's tokenIntegrations."
                            )
                            .toString()
                        : undefined
                  }
                />
              </span>
            )}
            {record.provisioned && (
              <span style={{ marginLeft: 8 }}>
                <StatusBadge
                  tone="neutral"
                  label="Provisioned"
                  title={i18n
                    .t('Managed by your identity provider over SCIM, which disables them and sets their groups.')
                    .toString()}
                />
              </span>
            )}
          </span>
        ),
      },
      {
        key: 'roles',
        title: <Translation>Platform Roles</Translation>,
        dataIndex: 'roles',
        cell: (v: NameAlias[]) => {
          return (
            <span className="role-chips">
              {(v || []).map((item: NameAlias) => (
                <Chip key={item.name}>{item.alias || item.name}</Chip>
              ))}
            </span>
          );
        },
      },
      {
        key: 'groups',
        title: <Translation>Groups</Translation>,
        dataIndex: 'name',
        cell: (_: string, __: number, record: User) => (
          <span className="role-chips">
            {userGroups(record).map((g) => (
              <span
                key={g.name}
                title={
                  g.from === 'scim'
                    ? i18n.t('From SCIM').toString()
                    : g.from === 'both'
                      ? i18n.t('From SCIM and the last sign-in').toString()
                      : i18n.t('From the last sign-in').toString()
                }
              >
                <Chip>
                  {g.name}
                  {g.from !== 'sign-in' && <span className="group-from-scim"> SCIM</span>}
                </Chip>
              </span>
            ))}
          </span>
        ),
      },
      {
        key: 'status',
        title: <Translation>Status</Translation>,
        dataIndex: 'disabled',
        cell: (disabled: boolean) => (
          <StatusBadge tone={disabled ? 'neutral' : 'healthy'} label={disabled ? 'Disabled' : 'Active'} />
        ),
      },
      {
        key: 'email',
        title: <Translation>Email</Translation>,
        dataIndex: 'email',
        cell: (v: string) => {
          return <span>{v}</span>;
        },
      },
      {
        key: 'createTime',
        title: <Translation>CreateTime</Translation>,
        dataIndex: 'createTime',
        cell: (v: string) => {
          if (v) {
            return <span>{momentDate(v)}</span>;
          }
          return '';
        },
      },
      {
        key: 'signIn',
        title: <Translation>Sign-in</Translation>,
        dataIndex: 'signIn',
        cell: (v?: string) => {
          if (v?.startsWith('sso:')) {
            return <span>SSO ({v.slice(4)})</span>;
          }
          if (v === 'password') {
            return <Translation>Password</Translation>;
          }
          return '';
        },
      },
      {
        key: 'lastLoginTime',
        title: <Translation>LastLoginTime</Translation>,
        dataIndex: 'lastLoginTime',
        cell: (v: string) => {
          if (v) {
            return <span>{momentDate(v)}</span>;
          }
          return '';
        },
      },
      {
        key: 'callLimit',
        title: <Translation>Call limit</Translation>,
        dataIndex: 'callLimit',
        cell: (v: CallLimit | undefined) => {
          if (!v) {
            return <span style={{ color: '#8a94a6' }}>{i18n.t("The server's").toString()}</span>;
          }
          return v.perSecond > 0 ? (
            <span>
              {v.perSecond}/s, {i18n.t('burst').toString()} {v.burst}
            </span>
          ) : (
            <span>{i18n.t('No limit').toString()}</span>
          );
        },
      },
      {
        key: 'operation',
        title: <Translation>Actions</Translation>,
        dataIndex: 'operation',
        cell: (v: string, i: number, record: User) => {
          return (
            <Fragment>
              <If condition={!this.state.dex && !record.service}>
                <Permission request={{ resource: `user:${record.name}`, action: 'update' }} project={''}>
                  <RowAction
                    icon={<AiOutlineKey />}
                    label="Reset Password"
                    onClick={() => {
                      this.onResetPassword(record);
                    }}
                  />
                </Permission>
              </If>
              <Permission request={{ resource: `user:${record.name}`, action: 'update' }} project={''}>
                <RowAction
                  icon={<AiOutlineEdit />}
                  label="Edit"
                  onClick={() => {
                    this.onEdit(record);
                  }}
                />
              </Permission>
              <Permission
                request={{
                  resource: `user:${record.name}`,
                  action: record.disabled ? 'enable' : 'disable',
                }}
                project={''}
              >
                <RowAction
                  icon={record.disabled ? <AiOutlineCheckCircle /> : <AiOutlineStop />}
                  label={record.disabled ? 'Enable' : 'Disable'}
                  danger={!record.disabled}
                  onClick={() => this.onChangeStatus(record)}
                />
              </Permission>
              {/* The install makes its accounts again at its next start. */}
              <If condition={!record.installed}>
                <Permission request={{ resource: `user:${record.name}`, action: 'delete' }} project={''}>
                  <RowAction
                    icon={<AiOutlineDelete />}
                    label="Delete"
                    danger
                    onClick={() => {
                      this.onDelete(record);
                    }}
                  />
                </Permission>
              </If>
            </Fragment>
          );
        },
      },
    ];

    const {
      name,
      alias,
      email,
      dataSource,
      isUserDialogVisible,
      isEditUser,
      editUser,
      page,
      pageSize,
      total,
      isLoading,
      isResetPasswordDialog,
      isResetPassword,
      rolesList,
    } = this.state;
    return (
      <Fragment>
        <div className="user-wrapper">
          <section>
            <ListTitle
              title="Users"
              subTitle="Basic authorization management is provided for local users by default, but SSO authentication is strongly recommended"
              extButtons={[
                <Permission request={{ resource: 'user:*', action: 'create' }} project={''}>
                  <Button type="primary" onClick={this.handleClickCreate}>
                    <Translation>New User</Translation>
                  </Button>
                </Permission>,
              ]}
            />
          </section>

          <section>
            <SelectSearch
              name={name}
              alias={alias}
              email={email}
              handleChangName={(nameValue: string) => {
                this.handleChangName(nameValue);
              }}
              handleChangAlias={(aliasValue: string) => {
                this.handleChangAlias(aliasValue);
              }}
              handleChangEmail={(emailValue: string) => {
                this.handleChangEmail(emailValue);
              }}
            />
          </section>

          <section className="margin-top-20  user-list-wrapper">
            <Table locale={locale().Table} dataSource={dataSource} loading={isLoading}>
              {columns.map((col, key) => (
                <Column {...col} key={key} align={'left'} />
              ))}
            </Table>

            <Pagination
              className="margin-top-20 text-align-right"
              total={total}
              locale={locale().Pagination}
              size="medium"
              pageSize={pageSize}
              current={page}
              onChange={this.handleChange}
            />

            <If condition={isUserDialogVisible}>
              <CreateUser
                visible={isUserDialogVisible}
                isEditUser={isEditUser}
                editUser={editUser}
                rolesList={rolesList}
                onClose={this.onClose}
                onCreate={this.onCreate}
              />
            </If>

            <If condition={isResetPasswordDialog}>
              <ResetPassword
                visible={isResetPasswordDialog}
                editUser={editUser}
                isResetPassword={isResetPassword}
                onClose={this.onResetPassWordClose}
                onCreate={this.onResetPassWord}
              />
            </If>
          </section>
        </div>
      </Fragment>
    );
  }
}

export default Users;
