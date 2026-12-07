import { Grid, Input, Select } from '@alifd/next';
import React from 'react';

import type { SecretSummary } from '@velaux/data';
import { listConfigSecrets } from '../../../../api/config';
import { Translation } from '../../../../components/Translation';
import i18n from '../../../../i18n';
import { locale } from '../../../../utils/locale';
import { defaultSecretKey } from '../../../../utils/propertiesSource';

type SecretRef = { name: string; key?: string };

type Props = {
  project?: string;
  value?: SecretRef;
  onChange: (value: SecretRef) => void;
  disabled?: boolean;
};

type State = {
  secrets: SecretSummary[];
  loading: boolean;
  // refused is set when the user may not list the Secrets, so they type the name.
  refused?: boolean;
};

// SecretSource picks the Secret key a config reads its properties from, among
// the Secrets of its namespace that the user may see.
class SecretSource extends React.Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { secrets: [], loading: true };
  }

  componentDidMount() {
    listConfigSecrets(this.props.project)
      .then((res: any) => this.setState({ secrets: res?.secrets || [] }))
      .catch(() => this.setState({ refused: true }))
      .finally(() => this.setState({ loading: false }));
  }

  chooseSecret = (name: string) => {
    const keys = this.state.secrets.find((s) => s.name === name)?.keys || [];
    this.props.onChange({ name, key: defaultSecretKey(keys) });
  };

  render() {
    const { Row, Col } = Grid;
    const { value, disabled } = this.props;
    const { secrets, loading, refused } = this.state;
    const keys = secrets.find((s) => s.name === value?.name)?.keys || [];
    return (
      <div>
        <Row gutter={16}>
          <Col span={14}>
            <div className="secret-source-label">
              <Translation>Secret</Translation>
            </div>
            {refused ? (
              <Input
                value={value?.name}
                disabled={disabled}
                placeholder={i18n.t('The name of a Secret in this namespace').toString()}
                onChange={(name: string) => this.props.onChange({ name, key: value?.key })}
                style={{ width: '100%' }}
              />
            ) : (
              <Select
                value={value?.name}
                disabled={disabled}
                showSearch
                locale={locale().Select}
                state={loading ? 'loading' : undefined}
                placeholder={i18n.t('Choose a Secret').toString()}
                dataSource={secrets.map((s) => ({ label: s.name, value: s.name }))}
                onChange={this.chooseSecret}
                style={{ width: '100%' }}
              />
            )}
          </Col>
          <Col span={10}>
            <div className="secret-source-label">
              <Translation>Key</Translation>
            </div>
            {refused || keys.length === 0 ? (
              <Input
                value={value?.key}
                disabled={disabled || !value?.name}
                placeholder="properties"
                onChange={(key: string) => this.props.onChange({ name: value?.name || '', key })}
                style={{ width: '100%' }}
              />
            ) : (
              <Select
                value={value?.key}
                disabled={disabled}
                locale={locale().Select}
                dataSource={keys}
                onChange={(key: string) => this.props.onChange({ name: value?.name || '', key })}
                style={{ width: '100%' }}
              />
            )}
          </Col>
        </Row>
        <p className="secret-source-help">
          {refused ? (
            <Translation>You may not list the Secrets here, so type the name of one you can read.</Translation>
          ) : (
            <Translation>{"The key must hold all of the config's properties as a JSON object."}</Translation>
          )}
        </p>
      </div>
    );
  }
}

export default SecretSource;
