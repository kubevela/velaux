import { Card, Field, Form, Grid, Input, Loading, Message, Select, Button, Table } from '@alifd/next';
import { enabledAddonNames } from '../../../../utils/enabledAddons';
import { requiresAddonReason } from '../../../../components/RequiresAddon';
import { pickerOption } from '../../../../utils/requiresAddon';
import React from 'react';
import { connect } from 'dva';

import { createSource, getExpressionEnv, setExpressionOptIn, updateSource } from '../../../../api/application';
import { detailSourceDefinition, getSourceDefinitions } from '../../../../api/definitions';
import { VersionSelect } from '../../../../components/VersionSelect';
import { joinType, splitType } from '../../../../utils/definitionVersion';
import { AwaitingType } from '../../../../components/AwaitingType';
import ModalWithFooter from '../../../../components/ModalWithFooter';
import { If } from '../../../../components/If';
import Permission from '../../../../components/Permission';
import { Translation } from '../../../../components/Translation';
import DefinitionPropertiesForm from '../../../../components/DefinitionPropertiesForm';
import { RedirectedNotice } from '../../../../components/RedirectedNotice';
import { propertiesRule } from '../../../../utils/definitionPlugin';
import type { ExpressionContext } from '../../../../components/UISchema';
import type { ExpressionEnv } from '../../../../extends/ExpressionEditor';
import i18n from '../../../../i18n';
import type { ApplicationSource, DefinitionBase, DefinitionDetail } from '@velaux/data';
import { locale } from '../../../../utils/locale';
import { deployNamespaces, isUsable } from '../../../../utils/restrictions';
import type { DeployTarget } from '../../../../utils/restrictions';
import { sourceBindingName, sourceFields, sourceNamePattern } from '../../../../utils/source';

const { Row, Col } = Grid;

// autoUpdateOption and autoUpdateValue map a binding's autoUpdate to the
// select's options and back: unset is "default", the controller's setting.
function autoUpdateOption(autoUpdate?: boolean): string {
  if (autoUpdate === undefined) {
    return 'default';
  }
  return autoUpdate ? 'on' : 'off';
}

function autoUpdateValue(option?: string): boolean | undefined {
  if (option === 'on') {
    return true;
  }
  return option === 'off' ? false : undefined;
}

type Props = {
  appName: string;
  project: string;
  source?: ApplicationSource;
  // envbinding are where the application deploys, whose namespaces a source
  // type's restrictions are checked against.
  envbinding?: DeployTarget[];
  onClose: () => void;
  onOK: () => void;
  dispatch?: ({}) => {};
};

type State = {
  // submitted says a save was tried, so the form shows every error.
  submitted?: boolean;
  // propertiesValid is whether the properties form can be saved as it stands.
  propertiesValid?: boolean;
  definitions: DefinitionBase[];
  definition?: DefinitionDetail;
  loading: boolean;
  saving: boolean;
  expressionEnv?: ExpressionEnv;
  // enabledAddons are the addons enabled, for the types that require one.
  enabledAddons?: string[];
};

@connect()
class SourceDialog extends React.Component<Props, State> {
  field: Field;
  uiSchemaRef: React.RefObject<DefinitionPropertiesForm>;
  // suggestedName is the binding the dialog last filled in from the type.
  suggestedName = '';

  constructor(props: Props) {
    super(props);
    this.state = { definitions: [], loading: false, saving: false };
    this.field = new Field(this, {
      onChange: (name: string, value: any) => {
        if (name === 'type') {
          // Name the binding after the type, unless one was typed by hand.
          const current = this.field.getValue<string>('name');
          if (!this.props.source && (!current || current === this.suggestedName)) {
            this.suggestedName = value ? sourceBindingName(value) : '';
            this.field.setValue('name', this.suggestedName);
          }
          this.field.remove('properties');
          this.field.setValue('sourceVersion', undefined);
          this.setState({ definition: undefined }, () => this.loadDefinition(value));
        }
      },
    });
    this.uiSchemaRef = React.createRef();
  }

  // componentDidUpdate lists the types again once the application's
  // environments, and so the namespaces to check them against, have loaded.
  componentDidUpdate(prev: Props) {
    if (deployNamespaces(prev.envbinding).join(',') !== deployNamespaces(this.props.envbinding).join(',')) {
      this.loadDefinitions();
    }
  }

  // loadDefinitions lists the source types usable in every namespace the
  // application deploys to. Without a namespace to check, an unfiltered list
  // offers types the webhook then refuses, so none are offered.
  loadDefinitions = () => {
    const namespaces = deployNamespaces(this.props.envbinding);
    if (namespaces.length === 0) {
      this.setState({ definitions: [] });
      return;
    }
    getSourceDefinitions(this.props.project, namespaces).then((res) => {
      if (res) {
        this.setState({ definitions: (res.definitions || []).filter(isUsable) });
      }
    });
  };

  componentDidMount() {
    enabledAddonNames().then((enabledAddons) => this.setState({ enabledAddons }));
    const { dispatch, appName, project, source } = this.props;
    if (dispatch) {
      dispatch({ type: 'uischema/setAppName', payload: appName });
      dispatch({ type: 'uischema/setProject', payload: project });
    }
    this.loadExpressionEnv();
    this.loadDefinitions();
    if (source) {
      const pinned = splitType(source.type);
      this.field.setValues({
        name: source.name,
        type: pinned.name,
        sourceVersion: pinned.version,
        properties: source.properties,
        autoUpdate: autoUpdateOption(source.autoUpdate),
      });
      this.loadDefinition(pinned.name, pinned.version);
    }
  }

  // loadExpressionEnv reads what this source's properties may read: the context
  // and the sources declared before it, or every source when it is new.
  loadExpressionEnv = async () => {
    const { appName, source } = this.props;
    try {
      const env: ExpressionEnv = await getExpressionEnv(appName, 'source', source?.name);
      this.setState({ expressionEnv: env });
    } catch (e) {
      this.setState({ expressionEnv: undefined });
    }
  };

  setExpressionOptIn = async (on: boolean): Promise<boolean> => {
    try {
      await setExpressionOptIn(this.props.appName, on);
    } catch (e) {
      return false;
    }
    await this.loadExpressionEnv();
    return true;
  };

  expressionContext = (): ExpressionContext => ({
    appName: this.props.appName,
    surface: 'source',
    source: this.props.source?.name,
    env: this.state.expressionEnv,
    onOptIn: this.setExpressionOptIn,
  });

  // loadDefinition loads a source type's form, at the version it is pinned to
  // or the latest.
  loadDefinition = (type: string, version?: string) => {
    if (!type) {
      return;
    }
    this.setState({ loading: true });
    detailSourceDefinition({ project: this.props.project, name: type, revision: version })
      .then((res) => {
        if (res) {
          this.setState({ definition: res });
        }
      })
      .finally(() => this.setState({ loading: false }));
  };

  onSubmit = () => {
    if (!this.state.submitted) {
      this.setState({ submitted: true }, this.onSubmit);
      return;
    }
    this.field.validate((error: any, values: any) => {
      if (error) {
        return;
      }
      const { appName, source } = this.props;
      const { name, properties } = values;
      const type = joinType(values.type, this.field.getValue('sourceVersion'));
      const autoUpdate = autoUpdateValue(values.autoUpdate);
      this.setState({ saving: true });
      const request = source
        ? updateSource(appName, source.name, { type, properties: JSON.stringify(properties || {}), autoUpdate })
        : createSource(appName, { name, type, properties: JSON.stringify(properties || {}), autoUpdate });
      request
        .then((res) => {
          if (res) {
            Message.success(source ? i18n.t('Source updated successfully') : i18n.t('Source added successfully'));
            this.props.onOK();
          }
        })
        .finally(() => this.setState({ saving: false }));
    });
  };

  render() {
    const { onClose, source, appName, project } = this.props;
    const { definitions, definition, loading, saving } = this.state;
    const init = this.field.init;
    const name = this.field.getValue<string>('name') || (source && source.name) || '<name>';
    const fields = sourceFields(name, definition?.outputSchema);
    // The source's type comes first; the rest waits for it.
    const ready = source != undefined || !!this.field.getValue('type');
    return (
      <ModalWithFooter
        title={source ? i18n.t('Update Source') : i18n.t('New Source')}
        onClose={onClose}
        extButtons={[
          <Button key="cancel" type="secondary" onClick={onClose}>
            {i18n.t('Cancel').toString()}
          </Button>,
          <Permission
            key="submit"
            request={{
              resource: `project:${project}/application:${appName}/source:*`,
              action: source ? 'update' : 'create',
            }}
            project={project}
          >
            <Button
              type="primary"
              onClick={this.onSubmit}
              disabled={this.state.propertiesValid === false}
              title={
                this.state.propertiesValid === false
                  ? i18n.t('Fix the highlighted properties first').toString()
                  : undefined
              }
              loading={saving}
            >
              {source ? i18n.t('Update').toString() : i18n.t('Create').toString()}
            </Button>
          </Permission>,
        ]}
      >
        <Form field={this.field}>
          <Card contentHeight="auto" title={i18n.t('Source').toString()}>
            <Row wrap={true}>
              <Col span={12} style={{ padding: '0 8px' }}>
                <Form.Item label={i18n.t('Source Type').toString()} required>
                  <Select
                    {...init('type', {
                      rules: [{ required: true, message: i18n.t('Please select the source type.').toString() }],
                    })}
                    locale={locale().Select}
                    showSearch
                    dataSource={definitions.map((d) =>
                      pickerOption(d, this.state.enabledAddons, requiresAddonReason, i18n.t('current'))
                    )}
                  />
                </Form.Item>
              </Col>
              <Col span={12} style={{ padding: '0 8px' }}>
                <Form.Item label={i18n.t('Version').toString()}>
                  <VersionSelect
                    definitionType="source"
                    project={this.props.project}
                    name={this.field.getValue('type')}
                    value={this.field.getValue('sourceVersion')}
                    onChange={(version?: string) => {
                      this.field.setValue('sourceVersion', version);
                      this.loadDefinition(this.field.getValue('type'), version);
                    }}
                  />
                </Form.Item>
              </Col>
            </Row>
            <AwaitingType ready={ready}>
              <Row wrap={true}>
                <Col span={12} style={{ padding: '0 8px' }}>
                  <Form.Item label={i18n.t('Name').toString()} required>
                    <Input
                      {...init('name', {
                        rules: [
                          {
                            required: true,
                            pattern: sourceNamePattern,
                            message: i18n.t('Letters, digits and underscores, as in clusterInfo').toString(),
                          },
                        ],
                      })}
                      disabled={source != undefined}
                      locale={locale().Input}
                    />
                  </Form.Item>
                </Col>
              </Row>
              <Row>
                <Col span={12} style={{ padding: '0 8px' }}>
                  <Form.Item
                    label={i18n.t('Auto Update').toString()}
                    help={i18n
                      .t('Whether a change to the value updates what reads it, without a new deploy')
                      .toString()}
                  >
                    <Select
                      {...init('autoUpdate', { initValue: 'default' })}
                      locale={locale().Select}
                      dataSource={[
                        {
                          label: i18n.t('Default: the cluster setting, held by a deploy').toString(),
                          value: 'default',
                        },
                        { label: i18n.t('On: refresh live').toString(), value: 'on' },
                        { label: i18n.t('Off: wait for the next deploy').toString(), value: 'off' },
                      ]}
                    />
                  </Form.Item>
                </Col>
              </Row>
            </AwaitingType>
            <If condition={definition?.description}>
              <Message type="help">{definition?.description}</Message>
            </If>
          </Card>
          <AwaitingType ready={ready}>
            <Loading visible={loading} style={{ width: '100%' }}>
              <Card contentHeight="auto" style={{ marginTop: '8px' }} title={i18n.t('Source Properties').toString()}>
                <RedirectedNotice detail={definition} />
                <If condition={definition && (definition.uiSchema || []).length === 0}>
                  <Message type="notice">
                    <Translation>This source takes no parameters.</Translation>
                  </Message>
                </If>
                <If condition={definition && (definition.uiSchema || []).length > 0}>
                  <Form.Item required={true}>
                    <DefinitionPropertiesForm
                      submitted={this.state.submitted}
                      context={{ project: this.props.project, appName: this.props.appName }}
                      key={definition?.name}
                      {...init('properties', {
                        rules: [
                          propertiesRule(
                            () => this.uiSchemaRef.current,
                            i18n.t('Please check the properties of this source')
                          ),
                        ],
                      })}
                      uiSchema={definition?.uiSchema}
                      definition={{
                        type: 'source',
                        name: definition?.name || '',
                        description: definition?.description || '',
                      }}
                      onValidityChange={(valid: boolean) => this.setState({ propertiesValid: valid })}
                      ref={this.uiSchemaRef}
                      mode={source ? 'edit' : 'new'}
                      expressions={this.expressionContext()}
                    />
                  </Form.Item>
                </If>
                <If condition={!definition}>
                  <Message type="notice">
                    <Translation>Please select the source type first.</Translation>
                  </Message>
                </If>
              </Card>
              <If condition={fields.length > 0}>
                <Card
                  contentHeight="auto"
                  style={{ marginTop: '8px' }}
                  title={i18n.t('Readable Fields').toString()}
                  subTitle={i18n.t('Properties read these with $( ) expressions').toString()}
                >
                  <Table dataSource={fields} size="small" hasBorder={false} locale={locale().Table}>
                    <Table.Column
                      title={i18n.t('Expression').toString()}
                      dataIndex="path"
                      cell={(v: string) => <code>{`$(${v})`}</code>}
                    />
                    <Table.Column title={i18n.t('Type').toString()} dataIndex="type" width={140} />
                    <Table.Column title={i18n.t('Description').toString()} dataIndex="description" />
                  </Table>
                </Card>
              </If>
            </Loading>
          </AwaitingType>
        </Form>
      </ModalWithFooter>
    );
  }
}

export default SourceDialog;
