import { Button, Input, Switch } from '@alifd/next';
import React from 'react';
import { AiOutlineDelete } from 'react-icons/ai';

import type { UIParam } from '@velaux/data';
import i18n from '../../i18n';
import { canAddSwitch, switchRows, withSwitch, withoutSwitch } from '../../utils/switchMap';
import './index.less';

type Props = {
  id?: string;
  value?: Record<string, any>;
  onChange?: (value: any) => void;
  disabled?: boolean;
  // named are the switches the definition lists, with their labels.
  named?: UIParam[];
  // additional lets a name the definition does not list be added.
  additional?: boolean;
};

type State = {
  adding: string;
};

// SwitchMap draws a map of bools as one on/off row per name: those the
// definition lists, then any added by name.
class SwitchMap extends React.Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { adding: '' };
  }

  add = () => {
    const { value, onChange } = this.props;
    onChange?.(withSwitch(value, this.state.adding, true));
    this.setState({ adding: '' });
  };

  render() {
    const { id, value, onChange, disabled, named, additional } = this.props;
    const { adding } = this.state;
    const rows = switchRows(named, value);
    return (
      <div className="switch-map" id={id}>
        {rows.map((row) => (
          <div className="switch-map-row" key={row.key}>
            <div className="switch-map-name">
              <div>
                {row.label}
                {row.label !== row.key && <code className="switch-map-key">{row.key}</code>}
              </div>
              {row.description && <div className="switch-map-desc">{row.description}</div>}
            </div>
            {!row.named && !disabled && (
              <AiOutlineDelete
                className="switch-map-remove"
                title={i18n.t('Remove')}
                onClick={() => onChange?.(withoutSwitch(value, row.key))}
              />
            )}
            <Switch
              size="small"
              disabled={disabled}
              checked={row.on}
              onChange={(on: boolean) => onChange?.(withSwitch(value, row.key, on))}
            />
          </div>
        ))}
        {additional && !disabled && (
          <div className="switch-map-add">
            <Input
              size="small"
              placeholder={i18n.t('Another name')}
              value={adding}
              onChange={(v: string) => this.setState({ adding: v.trim() })}
              onPressEnter={() => canAddSwitch(adding, rows) && this.add()}
            />
            <Button size="small" disabled={!canAddSwitch(adding, rows)} onClick={this.add}>
              {i18n.t('Add')}
            </Button>
          </div>
        )}
      </div>
    );
  }
}

export default SwitchMap;
