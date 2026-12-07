import { Grid, Field, Form, Input, Button } from '@alifd/next';
import _ from 'lodash';
import React, { Component } from 'react';
// eslint-disable-next-line @typescript-eslint/no-unused-vars

import { getExpressionEnv, setExpressionOptIn } from '../../api/application';
import { detailWorkflowDefinition } from '../../api/workflows';
import { UISchemaContext, WorkflowContext } from '../../context';
import Group from '../../extends/Group';
import './index.less';
import { StepSelect } from '../../extends/StepSelect';
import i18n from '../../i18n';
import type { DefinitionDetail, ExpressionStep, WorkflowStepBase } from '@velaux/data';
import type { ExpressionEnv } from '../../extends/ExpressionEditor';
import { replaceUrl } from '../../utils/common';
import DrawerWithFooter from '../Drawer';
import { If } from '../If';
import { Translation } from '../Translation';
import DefinitionPropertiesForm from '../DefinitionPropertiesForm';
import { RedirectedNotice } from '../RedirectedNotice';
import { typeShortName } from '../../utils/definitionType';
import { propertiesRule } from '../../utils/definitionPlugin';
import type { ExpressionContext } from '../UISchema';

import { ConditionInput } from './condition-input';
import { InputItems } from './input-item';
import { OutputItems } from './output-item';
import { BiCodeBlock, BiLaptop } from 'react-icons/bi';

type Props = {
  onUpdate: (data: WorkflowStepBase) => void;
  step: WorkflowStepBase;
  isSubStep?: boolean;
  onClose: () => void;
  // inline draws the form alone, for a host that has its own frame and
  // buttons, and leaves out the alias and description it asks for itself.
  inline?: boolean;
  // scope is where the step sits in its workflow, for the steps and each its
  // property expressions read.
  scope?: ExpressionStep;
  // conditionScope is where its if sits, which reads each only in a looping
  // group's sub-step.
  conditionScope?: ExpressionStep;
};

type State = {
  // submitted says a save was tried, so the form shows every error.
  submitted?: boolean;
  definitionDetail?: DefinitionDetail;
  definitionLoading: boolean;
  propertiesMode: 'native' | 'code';
  expressionEnv?: ExpressionEnv;
  conditionEnv?: ExpressionEnv;
};

class StepForm extends Component<Props, State> {
  static contextType = WorkflowContext;
  field: Field;
  uiSchemaRef: React.RefObject<DefinitionPropertiesForm>;
  constructor(props: Props) {
    super(props);
    this.state = {
      definitionLoading: false,
      propertiesMode: 'native',
    };
    this.field = new Field(this, {
      onChange: (name: string, value: string) => {
        if (name == 'type') {
          this.field.setValue('name', typeShortName(value));
        }
      },
    });
    this.uiSchemaRef = React.createRef();
  }

  componentDidMount = () => {
    const { properties, type } = this.props.step;
    this.field.setValues(this.props.step);
    if (properties && typeof properties === 'string') {
      this.field.setValues({ properties: JSON.parse(properties) });
    }
    this.onDetailDefinition(type);
    this.loadExpressionEnv();
  };

  // appName is the application whose workflow this is; a pipeline has none,
  // and its steps take no expressions.
  appName = (): string | undefined => this.context?.appName;

  loadExpressionEnv = async () => {
    const appName = this.appName();
    if (!appName) {
      return;
    }
    try {
      const [env, conditionEnv]: ExpressionEnv[] = await Promise.all([
        getExpressionEnv(appName, 'workflowstep', undefined, undefined, this.props.scope),
        getExpressionEnv(appName, 'workflowstep', undefined, undefined, this.props.conditionScope),
      ]);
      this.setState({ expressionEnv: env, conditionEnv });
    } catch (e) {
      this.setState({ expressionEnv: undefined, conditionEnv: undefined });
    }
  };

  setExpressionOptIn = async (on: boolean): Promise<boolean> => {
    const appName = this.appName();
    if (!appName) {
      return false;
    }
    try {
      await setExpressionOptIn(appName, on);
    } catch (e) {
      return false;
    }
    await this.loadExpressionEnv();
    return true;
  };

  expressionContext = (): ExpressionContext | undefined => {
    const appName = this.appName();
    if (!appName) {
      return undefined;
    }
    return {
      appName,
      surface: 'workflowstep',
      step: this.props.scope,
      env: this.state.expressionEnv,
      onOptIn: this.setExpressionOptIn,
    };
  };

  setValues = (values: any | null) => {
    if (values) {
      const { consumerData } = values;
      this.field.setValues(consumerData);
    }
  };

  // collect validates the form and hands over the step with its values, or
  // nothing while any is invalid.
  collect = (done: (step?: WorkflowStepBase) => void) => {
    if (!this.state.submitted) {
      this.setState({ submitted: true }, () => this.collect(done));
      return;
    }
    this.field.validate((error, values) => {
      done(error ? undefined : { ...this.props.step, ...(values as Partial<WorkflowStepBase>) });
    });
  };

  onSubmit = () => {
    this.collect((step) => step && this.props.onUpdate(step));
  };

  onDetailDefinition = (value: string, callback?: () => void) => {
    this.setState({ definitionLoading: true });
    detailWorkflowDefinition({ project: this.context?.projectName || '', name: value })
      .then((re) => {
        if (re) {
          this.setState({ definitionDetail: re, definitionLoading: false });
          if (callback) {
            callback();
          }
        }
      })
      .catch(() => this.setState({ definitionLoading: false }));
  };

  handleChang = (value: string) => {
    this.removeProperties();
    this.field.setValues({ type: value });
    this.onDetailDefinition(value);
  };

  removeProperties = () => {
    this.field.remove('properties');
    this.setState({ definitionDetail: undefined });
  };

  render() {
    const { init } = this.field;
    const { Row, Col } = Grid;
    const FormItem = Form.Item;
    const { onClose } = this.props;
    const { definitionDetail, propertiesMode } = this.state;
    // The properties are checked by their form; a step with none to show (a
    // group) has nothing to check.

    const groupStep = this.field.getValue('type') == 'step-group';
    const { inline } = this.props;
    const form = (
      <Form field={this.field}>
        {!groupStep && (
          <Row>
            <Col span={24}>
              <Group
                title="Properties"
                description="Set the configuration parameters for the Workflow or Pipeline step."
                closed={false}
                required={true}
                hasToggleIcon={true}
              >
                <If condition={definitionDetail}>
                  <FormItem required={true}>
                    <If condition={definitionDetail && definitionDetail.uiSchema}>
                      <div className="flexright">
                        <Button
                          style={{ marginTop: '-12px', alignItems: 'center', display: 'flex' }}
                          onClick={() => {
                            if (propertiesMode === 'native') {
                              this.setState({ propertiesMode: 'code' });
                            } else {
                              this.setState({ propertiesMode: 'native' });
                            }
                          }}
                        >
                          {propertiesMode === 'native' && (
                            <BiCodeBlock size={14} title={i18n.t('Switch to the coding mode')} />
                          )}
                          {propertiesMode === 'code' && (
                            <BiLaptop size={14} title={i18n.t('Switch to the native mode')} />
                          )}
                        </Button>
                      </div>
                    </If>
                    <RedirectedNotice detail={definitionDetail} />
                    <UISchemaContext.Provider value={this.context}>
                      <DefinitionPropertiesForm
                        submitted={this.state.submitted}
                        context={{ appName: this.appName() }}
                        {...init('properties', {
                          rules: [
                            propertiesRule(
                              () => this.uiSchemaRef.current,
                              i18n.t('Please check the properties of the workflow step')
                            ),
                          ],
                        })}
                        enableCodeEdit={propertiesMode === 'code'}
                        uiSchema={definitionDetail && definitionDetail.uiSchema}
                        definition={{
                          type: 'workflowstep',
                          name: definitionDetail?.name || '',
                          description: definitionDetail?.description || '',
                        }}
                        ref={this.uiSchemaRef}
                        mode={'edit'}
                        expressions={this.expressionContext()}
                      />
                    </UISchemaContext.Provider>
                  </FormItem>
                </If>
              </Group>
            </Col>
          </Row>
        )}
        <Group
          title={i18n.t('Advanced Configs')}
          description={i18n.t('Configure the inputs, outputs, timeout, and dependsOn, etc fields for the step.')}
          initClose={true}
          hasToggleIcon
          required
        >
          <Row>
            <Col span={24} style={{ padding: '0 8px' }}>
              <Form.Item label={<Translation>DependsOn</Translation>}>
                <StepSelect disabled={false} {...init('dependsOn')} />
              </Form.Item>
            </Col>
          </Row>
          <Row wrap>
            <Col span={24} style={{ padding: '0 8px' }}>
              <FormItem
                label={<Translation>If</Translation>}
                help={
                  <div
                    dangerouslySetInnerHTML={{
                      __html: replaceUrl('Reference: http://kubevela.net/docs/end-user/workflow/if-condition'),
                    }}
                  />
                }
              >
                <ConditionInput
                  appName={this.appName()}
                  scope={this.props.conditionScope}
                  env={this.state.conditionEnv}
                  {...init('if', {
                    rules: [],
                  })}
                />
              </FormItem>
            </Col>

            {!groupStep && (
              <Col span={24} style={{ padding: '0 8px' }}>
                <FormItem
                  label={<Translation>Inputs</Translation>}
                  help={
                    <div
                      dangerouslySetInnerHTML={{
                        __html: replaceUrl('Reference: http://kubevela.net/docs/end-user/workflow/inputs-outputs'),
                      }}
                    />
                  }
                >
                  <InputItems {...init('inputs')} />
                </FormItem>
              </Col>
            )}
            {!groupStep && (
              <Col span={24} style={{ padding: '0 8px' }}>
                <FormItem
                  label={<Translation>Outputs</Translation>}
                  help={
                    <div
                      dangerouslySetInnerHTML={{
                        __html: replaceUrl('Reference: http://kubevela.net/docs/end-user/workflow/inputs-outputs'),
                      }}
                    />
                  }
                >
                  <OutputItems {...init('outputs')} />
                </FormItem>
              </Col>
            )}
          </Row>

          <Row>
            <Col span={12} style={{ padding: '0 8px' }}>
              <FormItem label={<Translation>Timeout</Translation>}>
                <Input
                  name="timeout"
                  {...init('timeout', {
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
            {!inline && (
              <Col span={12} style={{ padding: '0 8px' }}>
                <FormItem label={<Translation>Alias</Translation>}>
                  <Input
                    name="alias"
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
            )}
          </Row>

          {!inline && (
            <Row wrap>
              <Col span={24} style={{ padding: '0 8px' }}>
                <FormItem label={<Translation>Description</Translation>}>
                  <Input
                    name="description"
                    {...init('description', {
                      rules: [
                        {
                          maxLength: 256,
                          message: 'Enter a description that contains less than 256 characters.',
                        },
                      ],
                    })}
                  />
                </FormItem>
              </Col>
            </Row>
          )}
        </Group>
      </Form>
    );
    if (inline) {
      return form;
    }
    return (
      <DrawerWithFooter
        title={<Translation>{'Edit Step'}</Translation>}
        placement="right"
        width={800}
        onClose={onClose}
        onOk={this.onSubmit}
        extButtons={[
          <Button key={'cancel'} style={{ marginRight: '16px' }} onClick={onClose}>
            <Translation>Cancel</Translation>
          </Button>,
        ]}
      >
        {form}
      </DrawerWithFooter>
    );
  }
}

StepForm.contextType = WorkflowContext;

export default StepForm;
