import { Grid, Form, Input, Field, Button, Message, NumberPicker, Radio, Select } from '@alifd/next';
import React from 'react';

import { createUser, updateUser } from '../../../../api/users';
import ModalWithFooter from '../../../../components/ModalWithFooter';
import { Translation } from '../../../../components/Translation';
import i18n from '../../../../i18n';
import type { RolesBase, User } from '@velaux/data';
import { checkUserPassword, checkName } from '../../../../utils/common';
import { locale } from '../../../../utils/locale';
import { getSelectLabel } from '../../../../utils/utils';

type Props = {
  visible: boolean;
  isEditUser: boolean;
  editUser: User;
  rolesList: RolesBase[];
  onCreate: () => void;
  onClose: () => void;
};

type State = {
  loading: boolean;
};

class CreateUser extends React.Component<Props, State> {
  field: Field;
  constructor(props: Props) {
    super(props);
    this.field = new Field(this);
    this.state = {
      loading: false,
    };
  }

  componentDidMount() {
    const { isEditUser, editUser } = this.props;
    if (isEditUser && editUser) {
      const { alias, createTime, email, lastLoginTime, password, name, roles, callLimit } = editUser;
      const rolesName = roles?.map((item) => {
        return item.name;
      });
      this.field.setValues({
        name,
        alias,
        createTime,
        password,
        email,
        lastLoginTime,
        roles: rolesName,
        limitMode: !callLimit ? 'server' : callLimit.perSecond > 0 ? 'own' : 'none',
        perSecond: callLimit && callLimit.perSecond > 0 ? callLimit.perSecond : 20,
        burst: callLimit && callLimit.perSecond > 0 ? callLimit.burst : 60,
      });
    }
  }

  onClose = () => {
    this.props.onClose();
  };

  onCreate = () => {
    this.field.validate((error: any, values: any) => {
      if (error) {
        return;
      }
      const { isEditUser, editUser } = this.props;
      const { name, alias, email, password, roles, limitMode, perSecond, burst } = values;
      const service = this.isService();
      const limit =
        limitMode === 'own'
          ? { callLimit: { perSecond: Number(perSecond), burst: Number(burst) } }
          : limitMode === 'none'
            ? { callLimit: { perSecond: 0, burst: 0 } }
            : isEditUser
              ? { defaultCallLimit: true }
              : {};

      const params = service
        ? { name, alias, roles, ...limit, ...(isEditUser ? {} : { service: true }) }
        : {
            name,
            alias,
            email,
            password,
            roles,
            ...limit,
          };

      if (isEditUser && editUser.email) {
        delete (params as { email?: string }).email;
      }

      if (isEditUser) {
        updateUser(params).then((res) => {
          if (res) {
            Message.success(<Translation>User updated successfully</Translation>);
            this.props.onCreate();
          }
        });
      } else {
        createUser(params).then((res) => {
          if (res) {
            Message.success(<Translation>User created successfully</Translation>);
            this.props.onCreate();
          }
        });
      }
    });
  };

  // isService is whether the user is, or is being made as, a service account.
  isService = () => {
    const { isEditUser, editUser } = this.props;
    return isEditUser ? !!editUser?.service : this.field.getValue('kind') === 'service';
  };

  showTitle = () => {
    const { isEditUser } = this.props;
    if (isEditUser) {
      return <Translation>Edit User</Translation>;
    } else {
      return <Translation>New User</Translation>;
    }
  };

  showClickButtons = () => {
    const { isEditUser } = this.props;
    const { loading } = this.state;
    let createEle;
    if (isEditUser) {
      createEle = (
        <Button type="primary" onClick={this.onCreate} loading={loading}>
          <Translation>Update</Translation>
        </Button>
      );
    } else {
      createEle = (
        <Button type="primary" onClick={this.onCreate} loading={loading}>
          <Translation>Create</Translation>
        </Button>
      );
    }

    return [
      <Button type="secondary" onClick={this.onClose}>
        <Translation>Cancel</Translation>
      </Button>,
      createEle,
    ];
  };

  render() {
    const init = this.field.init;
    const { Row, Col } = Grid;
    const FormItem = Form.Item;
    const { isEditUser, editUser, rolesList } = this.props;

    const formItemLayout = {
      labelCol: {
        fixedSpan: 6,
      },
      wrapperCol: {
        span: 20,
      },
    };
    const rolesListSelect = getSelectLabel(rolesList);

    return (
      <React.Fragment>
        <ModalWithFooter
          title={this.showTitle()}
          width={760}
          onClose={this.onClose}
          extButtons={this.showClickButtons()}
        >
          <Form {...formItemLayout} field={this.field}>
            {!isEditUser && (
              <Row>
                <Col span={24} style={{ padding: '0 8px' }}>
                  <FormItem
                    label={<Translation>Kind</Translation>}
                    labelTextAlign="left"
                    help={
                      this.isService()
                        ? i18n
                            .t(
                              'A service account is for machines. It never signs in, so it has no password or email, and acts only through its Service Access Keys.'
                            )
                            .toString()
                        : undefined
                    }
                  >
                    <Radio.Group {...init('kind', { initValue: 'person' })}>
                      <Radio value="person">
                        <Translation>Person</Translation>
                      </Radio>
                      <Radio value="service">
                        <Translation>Service account</Translation>
                      </Radio>
                    </Radio.Group>
                  </FormItem>
                </Col>
              </Row>
            )}
            <Row>
              <Col span={12} style={{ padding: '0 8px' }}>
                <FormItem label={<Translation>Name</Translation>} required>
                  <Input
                    name="name"
                    placeholder={i18n.t('Please enter').toString()}
                    maxLength={32}
                    disabled={isEditUser ? true : false}
                    {...init('name', {
                      rules: [
                        {
                          required: true,
                          pattern: checkName,
                          message: (
                            <Translation>Please enter a valid name having alphanumeric characters only</Translation>
                          ),
                        },
                      ],
                    })}
                  />
                </FormItem>
              </Col>
              <Col span={12} style={{ padding: '0 8px' }}>
                <FormItem label={<Translation>Alias</Translation>}>
                  <Input
                    name="alias"
                    placeholder={i18n.t('Please input the alias').toString()}
                    {...init('alias', {
                      rules: [
                        {
                          minLength: 2,
                          maxLength: 64,
                          message: 'Enter a string of 2 to 64 characters.',
                        },
                      ],
                    })}
                  />
                </FormItem>
              </Col>
            </Row>
            <Row>
              {!isEditUser && !this.isService() && (
                <Col span={12} style={{ padding: '0 8px' }}>
                  <FormItem label={<Translation>Password</Translation>} required>
                    <Input
                      name="password"
                      htmlType="password"
                      autoComplete={'new-password'}
                      placeholder={i18n.t('Please input the password').toString()}
                      {...init('password', {
                        rules: [
                          {
                            required: true,
                            pattern: checkUserPassword,
                            message: (
                              <Translation>
                                Password must contain at least one letter and one number, and be 8-16 characters long
                              </Translation>
                            ),
                          },
                        ],
                      })}
                    />
                  </FormItem>
                </Col>
              )}
              {!this.isService() && (
                <Col span={12} style={{ padding: '0 8px' }}>
                  <FormItem label={<Translation>Email</Translation>} required>
                    <Input
                      name="email"
                      placeholder={i18n.t('Please input a email').toString()}
                      autoComplete={'off'}
                      disabled={isEditUser && editUser.email ? true : false}
                      {...init('email', {
                        rules: [
                          {
                            required: true,
                            format: 'email',
                            message: <Translation>Please input a valid email</Translation>,
                          },
                        ],
                      })}
                    />
                  </FormItem>
                </Col>
              )}
            </Row>

            <Row>
              <Col span={24} style={{ padding: '0 8px' }}>
                <FormItem
                  help={i18n
                    .t('Application developers should be assigned project roles instead of platform roles.')
                    .toString()}
                  label={<Translation>Platform Roles</Translation>}
                  labelTextAlign="left"
                >
                  <Select
                    {...init(`roles`, {
                      rules: [
                        {
                          required: false,
                          message: 'Please select roles',
                        },
                      ],
                    })}
                    locale={locale().Select}
                    mode="multiple"
                    dataSource={rolesListSelect}
                  />
                </FormItem>
              </Col>
            </Row>

            <Row>
              <Col span={24} style={{ padding: '0 8px' }}>
                <FormItem
                  label={<Translation>Call limit</Translation>}
                  labelTextAlign="left"
                  help={i18n
                    .t(
                      "How often this account's requests may come, its keys and tokens included. Each replica counts on its own."
                    )
                    .toString()}
                >
                  <Radio.Group {...init('limitMode', { initValue: 'server' })}>
                    <Radio value="server">
                      <Translation>The server&apos;s</Translation>
                    </Radio>
                    <Radio value="own">
                      <Translation>Its own</Translation>
                    </Radio>
                    <Radio value="none">
                      <Translation>No limit</Translation>
                    </Radio>
                  </Radio.Group>
                </FormItem>
              </Col>
            </Row>
            {this.field.getValue('limitMode') === 'own' && (
              <Row>
                <Col span={12} style={{ padding: '0 8px' }}>
                  <FormItem label={<Translation>Calls a second</Translation>} labelTextAlign="left" required>
                    <NumberPicker {...init('perSecond', { initValue: 20 })} min={0.1} step={1} precision={1} />
                  </FormItem>
                </Col>
                <Col span={12} style={{ padding: '0 8px' }}>
                  <FormItem label={<Translation>At once (burst)</Translation>} labelTextAlign="left" required>
                    <NumberPicker {...init('burst', { initValue: 60 })} min={1} step={10} />
                  </FormItem>
                </Col>
              </Row>
            )}
          </Form>
        </ModalWithFooter>
      </React.Fragment>
    );
  }
}

export default CreateUser;
