import type { Rule } from '@alifd/field';
import { Form, Field, Button, Select } from '@alifd/next';
import React from 'react';

import UISchema from '../../components/UISchema';
import type { Scope, ExpressionContext } from '../../components/UISchema';
import type { UIParam, GroupOption } from '@velaux/data';
import ArrayItemGroup from '../ArrayItemGroup';
import i18n from '../../i18n';
import { chosenOption, optionParams, splitOptions } from '../../utils/oneOf';

import './index.less';
import { If } from '../../components/If';
import { AiOutlineDelete } from 'react-icons/ai';
import { rowTitle } from '../../utils/rowTitle';

type Props = {
  _key?: string;
  parameterGroupOption: GroupOption[] | undefined;
  param: UIParam[] | undefined;
  onChange?: (params: any) => void;
  registerForm: (form: Field) => void;
  id: string;
  value?: any;
  label: string;
  mode: 'new' | 'edit';
  // parentScope is the form holding the list, which an item's condition
  // reaches with `../`.
  parentScope?: Scope;
  expressions?: ExpressionContext;
  // format `table` lays each item out as one row.
  format?: string;
  // rowKey names the field that identifies an item: unique, and its title.
  rowKey?: string;
  // itemLabel names the field that titles an item.
  itemLabel?: string;
};

type State = {
  structList: any[];
};

type StructItemProps = {
  option?: string[];
  // options are every branch of a list of +ui:oneOf structs.
  options?: GroupOption[];
  param?: UIParam[];
  id: string;
  init: any;
  labelTitle: string | React.ReactElement;
  delete: (id: string) => void;
  mode: 'new' | 'edit';
  parentScope?: Scope;
  expressions?: ExpressionContext;
  table?: boolean;
  // duplicate reports the item's row key when another item has it too.
  duplicate?: () => string | undefined;
};

type StructItemState = {
  // failures counts the checks that found an error in the item.
  failures: number;
};

class StructItem extends React.Component<StructItemProps, StructItemState> {
  uiRef: React.RefObject<UISchema>;
  constructor(props: StructItemProps) {
    super(props);
    this.state = { failures: 0 };
    this.uiRef = React.createRef();
  }
  validator = (rule: Rule, value: any, callback: (error?: string) => void) => {
    const dup = this.props.duplicate && this.props.duplicate();
    if (dup) {
      callback(`${dup} is used by another item`);
      return;
    }
    this.uiRef.current?.validate((error?: string) => {
      if (error) {
        this.setState({ failures: this.state.failures + 1 });
      }
      callback(error);
    });
  };
  getParamCount = (params: UIParam[] | undefined) => {
    let count = 0;
    if (!params && !Array.isArray(params)) {
      return count;
    }
    params.map((p) => {
      if (!p.disable && p.uiType != 'Ignore' && p.uiType != 'InnerGroup') {
        if (
          ['Structs', 'Strings', 'CertBase64', 'Group', 'ImageInput', 'K8sObjectsCode', 'KV', 'YAML'].indexOf(
            p.uiType
          ) > -1
        ) {
          count += 3;
        } else {
          count += 1;
        }
      }
      if (!p.disable && p.subParameters) {
        count += this.getParamCount(p.subParameters);
      }
    });
    return count;
  };
  render() {
    const { option, param, id, init, labelTitle } = this.props;
    let uiSchemas = param;
    const chosen = this.props.options?.find((o) => o.keys === option);
    if (chosen) {
      uiSchemas = optionParams(param, chosen, this.props.options || []);
    } else if (option && option.length > 0) {
      const paramMap =
        param &&
        param.reduce((pre: any, next) => {
          pre[next.jsonKey] = next;
          return pre;
        }, {});
      uiSchemas = option.map((key: string) => paramMap[key]);
    }
    const paramCount = this.props.table ? 0 : this.getParamCount(uiSchemas);
    return (
      <div className="struct-item-container">
        <If condition={paramCount > 3}>
          <div className="struct-item-content">
            <ArrayItemGroup
              id={id}
              failures={this.state.failures}
              labelTitle={labelTitle}
              delete={(structId: string) => {
                this.props.delete(structId);
              }}
            >
              <UISchema
                {...init(`struct${id}`, {
                  rules: [
                    {
                      validator: this.validator,
                      message: 'please check config item',
                    },
                  ],
                })}
                uiSchema={uiSchemas}
                inline
                ref={this.uiRef}
                parentScope={this.props.parentScope}
                expressions={this.props.expressions}
                mode={this.props.mode}
              />
            </ArrayItemGroup>
          </div>
        </If>
        <If condition={paramCount <= 3}>
          <div className="struct-item-content">
            <UISchema
              {...init(`struct${id}`, {
                rules: [
                  {
                    validator: this.validator,
                    message: 'please check config item',
                  },
                ],
              })}
              uiSchema={uiSchemas}
              inline
              ref={this.uiRef}
              parentScope={this.props.parentScope}
              expressions={this.props.expressions}
              mode={this.props.mode}
            />
          </div>
          <div className="remove-option-container">
            <AiOutlineDelete
              onClick={() => {
                if (this.props.delete) {
                  this.props.delete(this.props.id);
                }
              }}
            />
          </div>
        </If>
      </div>
    );
  }
}

class Structs extends React.Component<Props, State> {
  field: Field;
  constructor(props: Props) {
    super(props);
    this.state = {
      structList: [],
    };
    this.field = new Field(this, {
      onChange: () => {
        this.setValues();
      },
    });
    this.props.registerForm(this.field);
  }

  componentDidMount = () => {
    this.initValue();
  };

  initValue = () => {
    const { value, parameterGroupOption } = this.props;
    if (value) {
      const structList: any[] = [];
      value.map((item: any, index: number) => {
        const key = Date.now().toString() + index;
        structList.push({
          key,
          // An item is drawn with the fields of the branch it was written for.
          option: parameterGroupOption?.length ? chosenOption(parameterGroupOption, item)?.keys : undefined,
          value: value,
        });
        this.field.setValue('struct' + key, item);
      });
      this.setState({ structList });
    }
  };

  setValues = () => {
    const values: any = this.field.getValues();
    const { onChange } = this.props;
    const result = Object.keys(values).map((key) => {
      return values[key];
    });
    if (onChange) {
      onChange(result);
    }
  };

  // addStructPlanItem adds an item, checking none: its fields show their
  // errors once changed or saved.
  addStructPlanItem = (option?: GroupOption, value?: any) => {
    const { structList } = this.state;
    const key = Date.now().toString();
    structList.push({
      key,
      option: option?.keys,
      value: value,
    });
    this.setState({
      structList,
    });
  };

  // duplicateKey is the row key of the item when another item has the same
  // one.
  duplicateKey = (key: string): string | undefined => {
    const { rowKey } = this.props;
    if (!rowKey) {
      return undefined;
    }
    const values: any = this.field.getValues();
    const own = values[`struct${key}`]?.[rowKey];
    if (own === undefined || own === '') {
      return undefined;
    }
    const clash = Object.keys(values).some((k) => k !== `struct${key}` && values[k]?.[rowKey] === own);
    return clash ? String(own) : undefined;
  };

  removeStructPlanItem = (key: string) => {
    const { structList } = this.state;
    structList.forEach((item, i) => {
      if (item.key === key) {
        structList.splice(i, 1);
      }
    });
    this.field.remove('struct' + key);
    this.setValues();
    this.setState({
      structList,
    });
  };

  // duplicateKeys are the row keys more than one item has.
  duplicateKeys = (): string[] => {
    const { rowKey } = this.props;
    if (!rowKey) {
      return [];
    }
    const values: any = this.field.getValues();
    const seen = new Set<string>();
    const dups = new Set<string>();
    Object.keys(values).forEach((k) => {
      const v = values[k]?.[rowKey];
      if (v === undefined || v === '') {
        return;
      }
      if (seen.has(String(v))) {
        dups.add(String(v));
      }
      seen.add(String(v));
    });
    return Array.from(dups);
  };

  render() {
    const { structList } = this.state;
    const { param, parameterGroupOption = [], label } = this.props;
    const { init } = this.field;
    const dups = this.duplicateKeys();
    return (
      <div className="struct-plan-container">
        <div className="struct-plan-group">
          <Form field={this.field}>
            {structList.map((struct: any, index: number) => {
              const fieldObj: any = this.field.getValues();
              const titleKey = this.props.itemLabel || this.props.rowKey || 'name';
              const labelTitle = (
                <span>
                  {label}:{' '}
                  <span style={{ marginLeft: '8px' }}>{rowTitle(index, fieldObj[`struct${struct.key}`]?.[titleKey])}</span>
                </span>
              );
              return (
                <StructItem
                  delete={this.removeStructPlanItem}
                  id={struct.key}
                  key={struct.key}
                  init={init}
                  option={struct.option}
                  options={parameterGroupOption}
                  param={param}
                  labelTitle={labelTitle}
                  mode={this.props.mode}
                  parentScope={this.props.parentScope}
                  expressions={this.props.expressions}
                  table={this.props.format === 'table'}
                  duplicate={() => this.duplicateKey(struct.key)}
                />
              );
            })}
          </Form>
          <If condition={dups.length > 0}>
            <div className="struct-plan-error">{`${dups.join(', ')} is used by more than one item`}</div>
          </If>
        </div>
        <div className="struct-plan-option">
          <If condition={parameterGroupOption.length === 0}>
            <Button
              className="ui-schema-add"
              onClick={() => {
                this.addStructPlanItem();
              }}
            >
              Add
            </Button>
          </If>

          <If condition={parameterGroupOption.length !== 0}>
            <Button.Group>
              {splitOptions(parameterGroupOption).common.map((item) => (
                <Button
                  className="ui-schema-add"
                  key={item.keys.join(',')}
                  onClick={() => this.addStructPlanItem(item)}
                >
                  {item.label || item.keys.join(':')}
                </Button>
              ))}
            </Button.Group>
            <If condition={splitOptions(parameterGroupOption).more.length > 0}>
              <Select
                className="struct-plan-more"
                placeholder={i18n.t('More')}
                value={undefined}
                style={{ marginLeft: 8, width: 160, textAlign: 'left' }}
                onChange={(label: string) =>
                  this.addStructPlanItem(parameterGroupOption.find((o) => o.label === label))
                }
                dataSource={splitOptions(parameterGroupOption).more.map((o) => ({ label: o.label, value: o.label }))}
              />
            </If>
          </If>
        </div>
      </div>
    );
  }
}

export default Structs;
