import { Button, Dialog, Input, Message } from '@alifd/next';
import React from 'react';

import i18n from '../../i18n';
import type { GenerateKind } from '../../utils/generate';
import { bcryptHash, randomHex, randomPassword } from '../../utils/generate';

type Props = {
  kind: GenerateKind;
  disabled?: boolean;
  onValue: (value: string) => void;
};

type State = {
  // asking is true while the bcrypt dialog asks for the password to hash.
  asking: boolean;
  password: string;
  hashing: boolean;
};

// GenerateValue is the Generate button of a field with a +ui:generate hint.
// A password or hex value goes straight into the field; for bcrypt it asks
// for the password, offering a random one to copy, and fills the field with
// the hash alone. Nothing leaves the browser.
class GenerateValue extends React.Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { asking: false, password: '', hashing: false };
  }

  onClick = () => {
    const { kind, onValue } = this.props;
    switch (kind) {
      case 'password':
        onValue(randomPassword());
        return;
      case 'hex32':
        onValue(randomHex());
        return;
      case 'bcrypt':
        this.setState({ asking: true, password: randomPassword() });
        return;
    }
  };

  copy = () => {
    navigator.clipboard?.writeText(this.state.password).then(
      () => Message.success(i18n.t('Password copied')),
      () => Message.error(i18n.t('Copy it by hand'))
    );
  };

  hash = () => {
    const { password } = this.state;
    if (!password) {
      return;
    }
    this.setState({ hashing: true });
    bcryptHash(password).then((hash) => {
      this.props.onValue(hash);
      this.setState({ asking: false, password: '', hashing: false });
    });
  };

  render() {
    const { disabled } = this.props;
    const { asking, password, hashing } = this.state;
    return (
      <>
        <Button className="generate-value" disabled={disabled} onClick={this.onClick}>
          {i18n.t('Generate')}
        </Button>
        <Dialog
          v2
          visible={asking}
          title={i18n.t('Hash a password')}
          width={480}
          onClose={() => this.setState({ asking: false, password: '' })}
          footer={
            <>
              <Button onClick={() => this.setState({ asking: false, password: '' })}>{i18n.t('Cancel')}</Button>
              <Button
                type="primary"
                loading={hashing}
                disabled={!password}
                onClick={this.hash}
                style={{ marginLeft: 8 }}
              >
                {i18n.t('Use the hash')}
              </Button>
            </>
          }
        >
          <p>
            {i18n.t(
              'The field keeps only the bcrypt hash. Copy the password now: it is not stored and cannot be shown again.'
            )}
          </p>
          <Input
            style={{ width: '100%' }}
            value={password}
            onChange={(v: string) => this.setState({ password: v })}
            addonAfter={<Button onClick={this.copy}>{i18n.t('Copy')}</Button>}
          />
        </Dialog>
      </>
    );
  }
}

export default GenerateValue;
