import type { Rule } from '@alifd/field';
import { Grid, Form, Input, Field, Button, Message, Card, Loading, Select, Dialog, Radio } from '@alifd/next';
import { connect } from 'dva';
import React from 'react';

import { createConfig, detailConfig, detailTemplate, listTemplates, updateConfig } from '../../../../api/config';
import { AwaitingType } from '../../../../components/AwaitingType';
import ModalWithFooter from '../../../../components/ModalWithFooter';
import { If } from '../../../../components/If';
import Permission from '../../../../components/Permission';
import { Translation } from '../../../../components/Translation';
import UISchema from '../../../../components/UISchema';
import i18n from '../../../../i18n';
import type { Config, ConfigTemplate, ConfigTemplateDetail, NamespacedName } from '@velaux/data';
import { checkName } from '../../../../utils/common';
import { namedTemplates } from '../../../../utils/configSource';
import type { PropertiesMode } from '../../../../utils/propertiesSource';
import { propertiesModes, propertiesRequest } from '../../../../utils/propertiesSource';

import SecretSource from './SecretSource';
import { locale } from '../../../../utils/locale';

import { needsDistribution } from './distribution';

type Props = {
  visible: boolean;
  template?: NamespacedName;
  configName?: string;
  // When creating or updating the config belong to a project, this field is required.
  project?: string;
  // templateNames limits a new config to these templates, chosen for it when
  // only one is left.
  templateNames?: string[];
  // onSuccess is told the name of a config just created.
  onSuccess: (name?: string) => void;
  onClose: () => void;
};

type State = {
  // submitted says a save was tried, so the form shows every error.
  submitted?: boolean;
  // propertiesValid is whether the properties form can be saved as it stands.
  propertiesValid?: boolean;
  templateDetail?: ConfigTemplateDetail;
  templateLoading: boolean;
  createLoading: boolean;
  propertiesMode: PropertiesMode;
  // secretRef is the Secret key the properties are read from, in the secret mode.
  secretRef?: { name: string; key?: string };
  templates?: ConfigTemplate[];
};

const modeLabels: Record<PropertiesMode, string> = {
  native: 'Form',
  code: 'Code',
  secret: 'From a Secret',
};

@connect()
class CreateConfigDialog extends React.Component<Props, State> {
  field: Field;
  uiSchemaRef: React.RefObject<UISchema>;
  constructor(props: Props) {
    super(props);
    this.field = new Field(this);
    this.state = {
      templateLoading: false,
      createLoading: false,
      propertiesMode: 'native',
    };
    this.field = new Field(this);
    this.uiSchemaRef = React.createRef();
  }

  componentDidMount() {
    const { configName, template } = this.props;
    if (configName) {
      this.onDetailConfig(() => {
        if (template) {
          this.onDetailTemplate(template);
        }
      });
    } else {
      if (template) {
        this.onDetailTemplate(template);
      }
    }
    this.loadTemplates();
  }

  // loadTemplates lists the templates a new config is chosen from, the
  // tenant's or the global ones, when the dialog was not opened on one.
  loadTemplates = () => {
    const { project, template } = this.props;
    if (template) {
      return;
    }
    listTemplates(project).then((res) => {
      const templates = namedTemplates<ConfigTemplate>(
        res && Array.isArray(res.templates) ? res.templates : [],
        this.props.templateNames
      );
      this.setState({ templates });
      if (this.props.templateNames && templates.length === 1) {
        this.chooseTemplate(templates[0].namespace + '/' + templates[0].name);
      }
    });
  };

  chooseTemplate = (value: string) => {
    let namespace: string | undefined;
    let name: string = value;
    if (value.includes('/')) {
      namespace = value.split('/')[0];
      name = value.split('/')[1];
    }
    this.field.remove('properties');
    this.setState({ templateDetail: undefined });
    this.onDetailTemplate({ name: name, namespace: namespace });
    this.field.setValue('template', value);
  };

  onDetailConfig = (callback?: () => void) => {
    const { configName, project } = this.props;
    if (configName) {
      detailConfig(configName, project).then((res: Config) => {
        if (res) {
          this.field.setValues({
            name: res.name,
            alias: res.alias,
            description: res.description,
            properties: res.properties,
          });
          if (res.propertiesFrom) {
            this.setState({ propertiesMode: 'secret', secretRef: res.propertiesFrom.secretRef });
          }
          if (callback) {
            callback();
          }
        }
      });
    }
  };
  onDetailTemplate = (template: NamespacedName) => {
    this.setState({ templateLoading: true });

    const { project } = this.props;
    detailTemplate(template, project)
      .then((re) => {
        if (re) {
          // A template takes only the ways its configs may be given properties.
          const modes = propertiesModes(re);
          const propertiesMode = modes.includes(this.state.propertiesMode) ? this.state.propertiesMode : modes[0];
          this.setState({ templateDetail: re, propertiesMode });
        }
      })
      .finally(() => {
        this.setState({ templateLoading: false });
      });
  };

  // secretChosen is whether the properties are given: always, unless they are to
  // come from a Secret not yet named.
  secretChosen = (): boolean => {
    if (this.state.propertiesMode !== 'secret' || this.state.secretRef?.name) {
      return true;
    }
    Message.error(i18n.t('Choose the Secret holding the properties').toString());
    return false;
  };

  onClose = () => {
    this.props.onClose();
  };

  onCreate = () => {
    if (!this.state.submitted) {
      this.setState({ submitted: true }, this.onCreate);
      return;
    }
    this.field.validate((error: any, values: any) => {
      if (error) {
        return;
      }
      const { template } = this.props;
      let templateName = template?.name;
      let namespace = template?.namespace;
      if (values.template) {
        if (values.template.includes('/')) {
          namespace = values.template.split('/')[0];
          templateName = values.template.split('/')[1];
        } else {
          templateName = values.template;
          namespace = '';
        }
      }
      if (!templateName) {
        return;
      }
      const { name, alias, description, properties } = values;
      if (!this.secretChosen()) {
        return;
      }
      const params = {
        alias,
        name,
        description,
        template: {
          name: templateName,
          namespace: namespace,
        },
        ...propertiesRequest(this.state.propertiesMode, properties, this.state.secretRef),
      };

      this.setState({ createLoading: true });
      createConfig(params, this.props.project)
        .then((res) => {
          if (res) {
            Message.success(<Translation>Config created successfully</Translation>);
            if (needsDistribution(templateName!, res, this.props.project)) {
              Dialog.confirm({
                content: i18n
                  .t(
                    'This config needs to be distributed, you should go to the project summary page to do it before you want to use it.'
                  )
                  .toString(),
                locale: locale().Dialog,
                onOk: () => {
                  this.props.onSuccess(name);
                },
                onCancel: () => {
                  this.props.onSuccess(name);
                },
              });
            } else {
              this.props.onSuccess(name);
            }
          }
        })
        .finally(() => {
          this.setState({ createLoading: false });
        });
    });
  };

  onUpdate = () => {
    if (!this.state.submitted) {
      this.setState({ submitted: true }, this.onUpdate);
      return;
    }
    this.field.validate((error: any, values: any) => {
      if (error) {
        return;
      }
      const { name, alias, description, properties } = values;
      if (!this.secretChosen()) {
        return;
      }
      const params = {
        alias,
        description,
        ...propertiesRequest(this.state.propertiesMode, properties, this.state.secretRef),
      };

      this.setState({ createLoading: true });
      updateConfig(name, params, this.props.project)
        .then((res) => {
          if (res) {
            Message.success(<Translation>Config updated successfully</Translation>);
            this.props.onSuccess();
          }
        })
        .finally(() => {
          this.setState({ createLoading: false });
        });
    });
  };

  render() {
    const { Row, Col } = Grid;
    const FormItem = Form.Item;
    const init = this.field.init;
    const formItemLayout = {
      labelCol: {
        fixedSpan: 6,
      },
      wrapperCol: {
        span: 20,
      },
    };
    const { configName, project, template } = this.props;
    const { createLoading, templateDetail, templateLoading, propertiesMode, templates } = this.state;

    const edit = configName != '' && configName != undefined;
    const modes = propertiesModes(templateDetail);
    // A new config's template comes first; the rest waits for it.
    const ready = edit || !!template || !!this.field.getValue('template');
    const buttons = [
      <Button type="secondary" onClick={this.onClose} style={{ marginRight: '16px' }}>
        <Translation>Cancel</Translation>
      </Button>,
    ];
    if (!edit) {
      buttons.push(
        <Permission
          request={{
            resource: project ? `project:${project}/config:${configName}` : `config:${configName}`,
            action: 'create',
          }}
          project={project}
        >
          <Button
            type="primary"
            onClick={this.onCreate}
            disabled={this.state.propertiesValid === false && propertiesMode !== 'secret'}
            title={
              this.state.propertiesValid === false && propertiesMode !== 'secret'
                ? i18n.t('Fix the highlighted properties first').toString()
                : undefined
            }
            loading={createLoading}
          >
            <Translation>Create</Translation>
          </Button>
        </Permission>
      );
    } else {
      buttons.push(
        <Permission
          request={{
            resource: project ? `project:${project}/config:${configName}` : `config:${configName}`,
            action: 'update',
          }}
          project={project}
        >
          <Button
            type="primary"
            onClick={this.onUpdate}
            disabled={this.state.propertiesValid === false && propertiesMode !== 'secret'}
            title={
              this.state.propertiesValid === false && propertiesMode !== 'secret'
                ? i18n.t('Fix the highlighted properties first').toString()
                : undefined
            }
            loading={createLoading}
          >
            <Translation>Update</Translation>
          </Button>
        </Permission>
      );
    }
    const validator = (rule: Rule, value: any, callback: (error?: string) => void) => {
      if (propertiesMode === 'secret' || !this.uiSchemaRef.current) {
        callback();
        return;
      }
      this.uiSchemaRef.current.validate(callback);
    };
    const templateOptions = templates?.map((tem) => {
      return {
        label: tem.namespace === 'vela-system' ? tem.alias || tem.name : `${tem.namespace}/${tem.alias || tem.name}`,
        value: tem.namespace + '/' + tem.name,
      };
    });
    return (
      <React.Fragment>
        <ModalWithFooter
          title={edit ? i18n.t('Edit Config') : i18n.t('New Config')}
          onClose={this.onClose}
          extButtons={buttons}
        >
          <Form {...formItemLayout} field={this.field}>
            {!template && (
              <Row>
                <Col span={24} style={{ padding: '0 8px' }}>
                  <FormItem required label={<Translation>Template</Translation>}>
                    <Select
                      dataSource={templateOptions}
                      locale={locale().Select}
                      name="template"
                      placeholder={i18n.t('Please select a template').toString()}
                      {...init('template', {
                        rules: [
                          {
                            required: true,
                            message: <Translation>Please select a template</Translation>,
                          },
                        ],
                      })}
                      onChange={this.chooseTemplate}
                    />
                  </FormItem>
                </Col>
              </Row>
            )}
            <AwaitingType ready={ready}>
              <Row>
                <Col span={12} style={{ padding: '0 8px' }}>
                  <FormItem
                    label={<Translation>Name</Translation>}
                    labelTextAlign="left"
                    required={true}
                    disabled={edit}
                  >
                    <Input
                      name="name"
                      placeholder={i18n.t('Please enter').toString()}
                      maxLength={32}
                      {...init('name', {
                        rules: [
                          {
                            required: true,
                            pattern: checkName,
                            message: <Translation>Please enter a valid name</Translation>,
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
                      placeholder={i18n.t('Please enter').toString()}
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
                <Col span={24} style={{ padding: '0 8px' }}>
                  <FormItem label={<Translation>Description</Translation>}>
                    <Input
                      locale={locale().Input}
                      name="description"
                      placeholder={i18n.t('Please enter').toString()}
                      {...init('description')}
                    />
                  </FormItem>
                </Col>
              </Row>

              <Row>
                <Col span={24} style={{ padding: '0 8px' }}>
                  <Loading visible={templateLoading} style={{ width: '100%' }}>
                    <Card
                      contentHeight={'auto'}
                      style={{ marginTop: '8px' }}
                      title={i18n.t('Properties').toString()}
                      className="withActions"
                      subTitle={
                        modes.length > 1 ? (
                          <Radio.Group
                            shape="button"
                            size="small"
                            value={propertiesMode}
                            onChange={(mode) => this.setState({ propertiesMode: mode as PropertiesMode })}
                          >
                            {modes.map((mode) => (
                              <Radio key={mode} value={mode}>
                                <Translation>{modeLabels[mode]}</Translation>
                              </Radio>
                            ))}
                          </Radio.Group>
                        ) : undefined
                      }
                    >
                      <If condition={propertiesMode === 'secret'}>
                        <SecretSource
                          project={project}
                          value={this.state.secretRef}
                          onChange={(secretRef) => this.setState({ secretRef })}
                        />
                      </If>
                      <FormItem required={true} style={propertiesMode === 'secret' ? { display: 'none' } : undefined}>
                        <If condition={propertiesMode !== 'secret' && templateDetail && templateDetail.uiSchema}>
                          <UISchema
                            submitted={this.state.submitted}
                            {...init(`properties`, {
                              rules: [
                                {
                                  validator: validator,
                                  message: i18n.t('Please check the config properties'),
                                },
                              ],
                            })}
                            enableCodeEdit={propertiesMode === 'code'}
                            uiSchema={templateDetail && templateDetail.uiSchema}
                            onValidityChange={(valid: boolean) => this.setState({ propertiesValid: valid })}
                            ref={this.uiSchemaRef}
                            mode={edit ? 'edit' : 'new'}
                          />
                        </If>
                      </FormItem>
                    </Card>
                  </Loading>

                  <If condition={ready && !templateDetail && !templateLoading}>
                    <Message type="notice">
                      <Translation>Can not load the template detail</Translation>
                    </Message>
                  </If>
                </Col>
              </Row>
            </AwaitingType>
          </Form>
        </ModalWithFooter>
      </React.Fragment>
    );
  }
}

export default CreateConfigDialog;
