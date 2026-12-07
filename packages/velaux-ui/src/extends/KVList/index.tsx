import { Button } from '@alifd/next';
import React from 'react';
import { AiOutlineDelete } from 'react-icons/ai';

import { Translation } from '../../components/Translation';
import type { UIParam } from '@velaux/data';
import { addKVRow, kvList, kvRows } from '../../utils/kvList';
import type { KVRow } from '../../utils/kvList';
import KV from '../KV';

import './index.less';

type Props = {
  id?: string;
  value?: Record<string, any>[];
  disabled?: boolean;
  additionalParameter?: UIParam;
  onChange?: (value?: Record<string, any>[]) => void;
};

type State = {
  rows: KVRow[];
};

// KVList edits a list of maps, such as `[...{[string]: string}]`: one set of
// key-value rows per item, each removable, with Add for another item.
class KVList extends React.Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { rows: kvRows(props.value) };
  }

  change = (edit: (rows: KVRow[]) => KVRow[]) => {
    this.setState(
      (state) => ({ rows: edit(state.rows) }),
      () => this.props.onChange?.(kvList(this.state.rows))
    );
  };

  render() {
    const { id, disabled, additionalParameter } = this.props;
    const { rows } = this.state;
    return (
      <div id={id} className="kv-list">
        {rows.map((row, i) => (
          <div className="kv-list-item" key={row.id}>
            <div className="kv-list-item-head">
              <span className="kv-list-item-title">
                <Translation>Item</Translation> {i + 1}
              </span>
              <Button
                text
                disabled={disabled}
                aria-label="Remove item"
                onClick={() => this.change((all) => all.filter((r) => r.id !== row.id))}
              >
                <AiOutlineDelete />
              </Button>
            </div>
            <KV
              id={`${row.id}-kv`}
              disabled={!!disabled}
              value={row.value}
              additional={true}
              additionalParameter={additionalParameter}
              onChange={(value) =>
                this.change((all) => all.map((r) => (r.id === row.id ? { ...r, value: { ...value } } : r)))
              }
            />
          </div>
        ))}
        <Button className="ui-schema-add" disabled={disabled} size="small" onClick={() => this.change(addKVRow)}>
          <Translation>Add Item</Translation>
        </Button>
      </div>
    );
  }
}

export default KVList;
