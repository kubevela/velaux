import { Input, Select } from '@alifd/next';
import React from 'react';

import type { QuantityKind } from '../../utils/quantity';
import { joinQuantity, quantityUnits, splitQuantity } from '../../utils/quantity';

type Props = {
  id?: string;
  value?: any;
  onChange?: (value: any) => void;
  disabled?: boolean;
  placeholder?: string;
  kind: QuantityKind;
};

type State = {
  amount: string;
  unit: string;
};

// QuantityInput is a CPU or memory quantity typed as an amount, with its unit
// chosen beside it. It writes the two joined as a string.
class QuantityInput extends React.Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = splitQuantity(props.value, props.kind);
  }

  // A value set from outside, such as a reset, is read afresh; one this
  // widget wrote is already in its state.
  componentDidUpdate(prev: Props) {
    const { value, kind } = this.props;
    if (value !== prev.value && value !== joinQuantity(this.state.amount, this.state.unit)) {
      this.setState(splitQuantity(value, kind));
    }
  }

  write = (amount: string, unit: string) => {
    this.setState({ amount, unit });
    this.props.onChange?.(joinQuantity(amount, unit));
  };

  render() {
    const { id, disabled, placeholder, kind } = this.props;
    const { amount, unit } = this.state;
    return (
      <Input
        id={id}
        disabled={disabled}
        autoComplete="off"
        placeholder={placeholder ? splitQuantity(placeholder, kind).amount : undefined}
        value={amount}
        onChange={(v: string) => this.write(v, unit)}
        addonAfter={
          <Select
            disabled={disabled}
            value={unit}
            style={{ width: 120 }}
            dataSource={quantityUnits[kind]}
            onChange={(u: string) => this.write(amount, u)}
          />
        }
      />
    );
  }
}

export default QuantityInput;
