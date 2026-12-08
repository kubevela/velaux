import type { Rule } from '@alifd/field';
import { Grid, Form, Input, Field, Button, Message } from '@alifd/next';
import React from 'react';
import type { AddonConfigTemplate, AddonRef } from '@velaux/data';

import { createAddonCredential } from '../../api/addons';
import ModalWithFooter from '../../components/ModalWithFooter';
import { Translation } from '../../components/Translation';
import UISchema from '../../components/UISchema';
import i18n from '../../i18n';
import { checkName } from '../../utils/common';

const { Row, Col } = Grid;

type Props = {
  addon: AddonRef;
  template: AddonConfigTemplate;
  // name is the Secret name the field already holds, if any.
  name?: string;
  // onSuccess is told the name of the Secret just made.
  onSuccess: (name: string) => void;
  onClose: () => void;
};

type State = {
  submitted?: boolean;
  propertiesValid?: boolean;
  creating?: boolean;
  // refusal is why the server refused the values, shown in the dialog.
  refusal?: string;
};

// AddonCredentialDialog makes the Secret an addon reads its credentials from,
// with the form of the addon's own Config template, before the addon (and so
// the template) is installed.
class AddonCredentialDialog extends React.Component<Props, State> {
  field: Field;
  uiSchemaRef: React.RefObject<UISchema>;

  constructor(props: Props) {
    super(props);
    this.field = new Field(this, {
      values: { name: props.name || props.template.name },
    });
    this.uiSchemaRef = React.createRef();
    this.state = {};
  }

  onCreate = () => {
    if (!this.state.submitted) {
      this.setState({ submitted: true }, this.onCreate);
      return;
    }
    this.field.validate((error: any, values: any) => {
      if (error) {
        return;
      }
      const { addon, template } = this.props;
      this.setState({ creating: true, refusal: undefined });
      createAddonCredential(addon, {
        template: template.name,
        name: values.name,
        properties: values.properties || {},
      })
        .then((res) => {
          Message.success(i18n.t('The Secret {{secret}} is created', { secret: res.secret }).toString());
          this.props.onSuccess(values.name);
        })
        .catch((err: any) => {
          this.setState({ refusal: err?.Message || i18n.t('The Secret could not be created').toString() });
        })
        .finally(() => this.setState({ creating: false }));
    });
  };

  render() {
    const { template } = this.props;
    const { propertiesValid, creating, refusal, submitted } = this.state;
    const init = this.field.init;
    const validator = (rule: Rule, value: any, callback: (error?: string) => void) => {
      if (!this.uiSchemaRef.current) {
        callback();
        return;
      }
      this.uiSchemaRef.current.validate(callback);
    };
    const buttons = [
      <Button key="cancel" type="secondary" onClick={this.props.onClose} style={{ marginRight: '16px' }}>
        <Translation>Cancel</Translation>
      </Button>,
      <Button
        key="create"
        type="primary"
        onClick={this.onCreate}
        disabled={propertiesValid === false}
        title={propertiesValid === false ? i18n.t('Fix the highlighted properties first').toString() : undefined}
        loading={creating}
      >
        <Translation>Create Secret</Translation>
      </Button>,
    ];
    return (
      <ModalWithFooter
        title={i18n.t('New {{template}}', { template: template.alias || template.name }).toString()}
        onClose={this.props.onClose}
        extButtons={buttons}
      >
        <Message type="notice" style={{ marginBottom: 16 }}>
          {template.description || (
            <Translation>
              {
                "From the addon's own template, read from its registry. Written as a Secret in vela-system, which the addon reads once enabled."
              }
            </Translation>
          )}
        </Message>
        <Form labelAlign="top" field={this.field}>
          <Row>
            <Col span={24} style={{ padding: '0 8px' }}>
              <Form.Item label={<Translation>Name</Translation>} required>
                <Input
                  name="name"
                  maxLength={63}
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
              </Form.Item>
            </Col>
          </Row>
          <Row>
            <Col span={24} style={{ padding: '0 8px' }}>
              <Form.Item required>
                <UISchema
                  submitted={submitted}
                  {...init('properties', {
                    rules: [{ validator, message: i18n.t('Please check the properties') }],
                  })}
                  uiSchema={template.uiSchema}
                  onValidityChange={(valid: boolean) => this.setState({ propertiesValid: valid })}
                  ref={this.uiSchemaRef}
                  mode="new"
                />
              </Form.Item>
            </Col>
          </Row>
          {refusal && (
            <Message type="error" style={{ margin: '0 8px' }}>
              {refusal}
            </Message>
          )}
        </Form>
      </ModalWithFooter>
    );
  }
}

export default AddonCredentialDialog;
