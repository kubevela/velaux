import React, { Component } from 'react';

import { InstallWithChoice } from '../InstallWithChoice';
import { Translation } from '../Translation';
import type {
  AddonRef,
  ExpressionStep,
  GroupOption,
  ParamCondition,
  UIParam,
  UIParamValidate,
  Definition,
} from '@velaux/data';

import type { Rule } from '@alifd/field';
import { Balloon, Form, Input, Radio, Select, Field, Switch, Divider, Collapse } from '@alifd/next';
import { AiOutlineLock } from 'react-icons/ai';

import './index.less';
import i18n from 'i18next';
import * as yaml from 'js-yaml';
import { v4 as uuid } from 'uuid';

import CPUNumber from '../../extends/CPUNumber';
import CertBase64 from '../../extends/CertBase64';
import ComponentPatches from '../../extends/ComponentPatches';
import ComponentSelect from '../../extends/ComponentSelect';
import DiskNumber from '../../extends/DiskNumber';
import Group from '../../extends/Group';
import HelmChartSelect from '../../extends/HelmChartSelect';
import HelmChartVersionSelect from '../../extends/HelmChartVersionSelect';
import HelmRepoSelect from '../../extends/HelmRepoSelect';
import HelmValues from '../../extends/HelmValues';
import ImageInput from '../../extends/ImageInput';
import K8sObjectsCode from '../../extends/K8sObjectsCode';
import KV from '../../extends/KV';
import KVList from '../../extends/KVList';
import MemoryNumber from '../../extends/MemoryNumber';
import PolicySelect from '../../extends/PolicySelect';
import SecretKeySelect from '../../extends/SecretKeySelect';
import Strings from '../../extends/Strings';
import Numbers from '../../extends/Numbers';
import Structs from '../../extends/Structs';
import StructMap from '../../extends/StructMap';
import YAMLCode from '../../extends/YAMLCode';
import ExpressionEditor from '../../extends/ExpressionEditor';
import { blockingIssue, hasExpression } from '../../extends/ExpressionEditor/completion';
import { checkDraftExpression, checkExpression } from '../../api/application';
import { latestByKey } from '../../utils/latest';
import { showsExpression } from '../../utils/expressionMode';
import type { ExpressionEnv } from '../../extends/ExpressionEditor';
import OptionsFromSelect, { isOptionsSource, secretSource } from '../../extends/OptionsFromSelect';
import { checkImageName, replaceUrl } from '../../utils/common';
import { isInstallWithField } from '../../utils/installWith';
import { locale } from '../../utils/locale';
import { getValue } from '../../utils/utils';
import { asWritten } from '../../utils/i18nOptions';
import { labelledOptions } from '../../utils/optionLabels';
import { matchesChoice, searchable } from '../../utils/selectSearch';
import { immutableLocked } from '../../utils/immutable';
import { fallbackUIType } from '../../utils/fallbackUIType';
import { enabledAddonNames } from '../../utils/enabledAddons';
import { docsLink } from '../../utils/docsLink';
import { generatable } from '../../utils/generate';
import { checkQuantity } from '../../utils/quantity';
import QuantityInput from '../../extends/QuantityInput';
import SwitchMap from '../../extends/SwitchMap';
import ScheduleInput from '../../extends/ScheduleInput';
import { checkCron, checkDuration } from '../../utils/schedule';
import { chosenOption, keepForOption, optionParams, splitOptions } from '../../utils/oneOf';
import { alwaysOn } from '../../utils/needsInput';
import { isSwitchMap } from '../../utils/switchMap';
import GenerateValue from '../../extends/GenerateValue';
import { conditionsHold, visibleValues, withDefaults } from '../../utils/conditions';
import { choiceMissingAddon, choiceOptions, paramMissingAddon } from '../../utils/requiresAddon';
import { RequiresAddonNote, requiresAddonReason } from '../RequiresAddon';
import DefinitionCode from '../DefinitionCode';
import Description from './Description';
import { If } from '../If';
import { errorTabs, formTabs, General, hidesAsAdvanced, isShort, tabOf, takesSeveral } from '../../utils/formLayout';
import type { FormTab } from '../../utils/formLayout';

// ExpressionContext says where a form's values are written, so its fields can
// take $( ) expressions: the application, and the surface (component, trait,
// workflowstep or source) that decides what an expression can read.
export type ExpressionContext = {
  appName: string;
  surface: string;
  // source names the source being edited, on the source surface: it reads only
  // the sources declared before it.
  source?: string;
  // component names the component being edited, or the one a trait is on: it
  // cannot read its own output.
  component?: string;
  // step is where a workflow step's value sits: the steps it reads, its loop.
  step?: ExpressionStep;
  // draft is an application being created, which the expression endpoints of
  // an existing one cannot answer for.
  draft?: boolean;
  env?: ExpressionEnv;
  // onOptIn turns the application's reading of expressions on or off,
  // resolving true once it has.
  onOptIn: (on: boolean) => Promise<boolean>;
};

// expressibleTypes are the widgets whose value an expression may replace.
const expressibleTypes = ['Input', 'Number', 'Switch', 'Select', 'Suggest'];

// fxWidth is the room the ƒx toggle takes at the right of an expression field.
const fxWidth = 30;

// Scope is an enclosing form, which a condition reaches with `../`.
export type Scope = {
  getValues: () => any;
  parent?: Scope;
};

export type UISchemaProps = Props;

type Props = {
  inline?: boolean;
  id?: string;
  value?: any;
  enableCodeEdit?: boolean;
  uiSchema?: UIParam[];
  onChange?: (params: any) => void;
  // onValidityChange hears whether the form can be saved as it stands: no
  // expression the server finds an error in, no required field left empty.
  onValidityChange?: (valid: boolean) => void;
  registerForm?: (form: Field) => void;
  disableRenderRow?: boolean;
  mode: 'new' | 'edit';
  advanced?: boolean;
  definition?: Definition;
  // deployed says the application has been deployed. Until it has, KubeVela
  // lets any parameter change, so none is locked; left unset, the form assumes
  // it has.
  deployed?: boolean;
  parentScope?: Scope;
  expressions?: ExpressionContext;
  // providedAddons are the addons the form installs itself, such as an addon's
  // own dependencies, which a parameter that requires one may count on.
  providedAddons?: string[];
  // addon is the addon version the form enables, whose own Config templates
  // make the Secrets its fields name before it is installed.
  addon?: AddonRef;
  // submitted says the page hosting the form has tried to save it. Until it
  // has, a field shows its errors only once it has been changed.
  submitted?: boolean;
};

// FormFrame is what a form's nested forms (groups, list items) read from the
// top-level form around them.
type FormFrame = {
  nested: boolean;
  submitted: boolean;
};

const FormFrameContext = React.createContext<FormFrame>({ nested: false, submitted: false });

// needsAddons reports whether any parameter, at any depth, requires an addon.
function needsAddons(schema?: UIParam[]): boolean {
  return (schema || []).some(
    (p) =>
      !!p.style?.requiresAddon ||
      needsAddons(p.subParameters) ||
      needsAddons(p.additionalParameter ? [p.additionalParameter] : [])
  );
}

// toJSRegExp compiles a CUE (RE2) pattern for the browser. A leading inline
// flag group such as (?i) becomes a JavaScript flag; a pattern JavaScript
// still cannot compile is not checked here, since the controller checks every
// value against the definition anyway.
export function toJSRegExp(pattern: string): RegExp | undefined {
  let source = pattern;
  let flags = '';
  const inline = /^\(\?([ims]+)\)/.exec(source);
  if (inline) {
    flags = Array.from(new Set(inline[1].split(''))).join('');
    source = source.substring(inline[0].length);
  }
  // RE2 spellings with a JavaScript equivalent: \A and \z anchor the whole
  // text (JavaScript would read them as the letters), (?P<name> names a group.
  source = source
    .replace(/(^|[^\\])\\A/g, '$1^')
    .replace(/(^|[^\\])\\z/g, '$1$$')
    .replace(/\(\?P</g, '(?<');
  try {
    return new RegExp(source, flags);
  } catch (e) {
    return undefined;
  }
}

// expressionKind is the type a param's value must have, for checking an
// expression written in its place.
function expressionKind(param: UIParam): string {
  switch (param.uiType) {
    case 'Number':
      return 'number';
    case 'Switch':
      return 'boolean';
    case 'Select':
      return typeof param.validate?.options?.[0]?.value === 'number' ? 'number' : 'string';
  }
  return 'string';
}

function convertRule(validate?: UIParamValidate) {
  const rules: Rule[] = [];
  if (!validate) {
    return [];
  }
  if (validate.required) {
    rules.push({
      required: true,
      message: 'This field is required.',
    });
  }
  if (validate.min != undefined) {
    rules.push({
      min: validate.min,
      message: validate.message || 'Enter a number greater than ' + validate.min,
    });
  }
  if (validate.max != undefined) {
    rules.push({
      max: validate.max,
      message: validate.message || 'Enter a number less than ' + validate.max,
    });
  }
  if (validate.minLength != undefined) {
    rules.push({
      minLength: validate.minLength,
      message: validate.message || `Enter a minimum of ${validate.minLength} characters.`,
    });
  }
  if (validate.maxLength != undefined) {
    rules.push({
      maxLength: validate.maxLength,
      message: validate.message || `Enter a maximum of ${validate.maxLength} characters.`,
    });
  }
  const pattern = validate.pattern && toJSRegExp(validate.pattern);
  if (pattern) {
    rules.push({
      pattern: pattern,
      message: validate.message || `Please enter a value that conforms to the specification. ` + validate.pattern,
    });
  }
  return rules;
}

type State = {
  // tab is the open tab of a top-level form; errorTabs are those holding a
  // field with an error.
  tab?: string;
  errorTabs?: string[];
  advanced: boolean;
  codeError?: string;
  // expressionKeys records the params switched to or from an expression;
  // others start in expression mode when their value holds one.
  expressionKeys: Record<string, boolean>;
  // enabledAddons are the addons enabled on the hub, read when a parameter
  // requires one; unset until read.
  enabledAddons?: string[];
  // oneOfChoice is the branch chosen in each +ui:oneOf group, by label.
  oneOfChoice: Record<string, string>;
};

class UISchema extends Component<Props, State> {
  static contextType = FormFrameContext;
  context!: FormFrame;
  form: Field;
  // touched holds the fields changed in this form, the ones that show their
  // errors before a save.
  touched = new Set<string>();
  registerForm: Record<string, Field>;
  // yamlErrors holds the parse error of each YAML field whose editor text is
  // not a map, keeping the form from submitting the value it had before.
  yamlErrors: Record<string, string> = {};
  // stored holds the values the form opened with. KubeVela locks an immutable
  // parameter only once a value has been deployed, so one that was never set
  // can still be filled in.
  stored: any;
  constructor(props: Props) {
    super(props);
    this.stored = props.value;
    const paramKeyMap: Record<string, UIParam> = {};
    this.props.uiSchema?.map((param) => {
      paramKeyMap[param.jsonKey] = param;
    });
    this.form = new Field(this, {
      onChange: (name: string, value: any) => {
        this.touched.add(name);
        const values: any = this.form.getValues();
        // Can not assign the empty value for the field with the number type
        if (paramKeyMap[name] && paramKeyMap[name].uiType == 'Number' && value === '') {
          delete values[name];
        }
        // Can not assign the empty value for the field with the array type
        if (Array.isArray(value) && value.length == 0) {
          delete values[name];
        }
        const { onChange } = this.props;
        if (onChange) {
          onChange(visibleValues(this.props.uiSchema, values, this.conditionValue));
        }
        this.reportValidity();
        this.refreshExpressionErrors();
      },
    });
    this.registerForm = {};
    if (this.props.registerForm) {
      this.props.registerForm(this.form);
    }
    this.state = {
      advanced: props.advanced || false,
      expressionKeys: {},
      oneOfChoice: {},
    };
  }

  componentDidMount = () => {
    this.setValues();
    this.reportValidity();
    this.refreshExpressionErrors();
    this.loadEnabledAddons();
  };

  loadEnabledAddons = () => {
    if (!needsAddons(this.props.uiSchema)) {
      return;
    }
    enabledAddonNames().then((enabledAddons) => {
      if (enabledAddons) {
        this.setState({ enabledAddons });
      }
    });
  };

  // A new schema, a new type or version, is judged afresh.
  componentDidUpdate(prev: Props) {
    if (prev.uiSchema !== this.props.uiSchema) {
      this.loadEnabledAddons();
      this.exprErrors = {};
      this.childInvalid = {};
      this.lastValid = undefined;
      this.reportValidity();
      this.refreshExpressionErrors();
    }
  }

  // exprErrors and childInvalid are the params whose expression has an error,
  // and the nested sections that are not valid.
  exprErrors: Record<string, boolean> = {};
  childInvalid: Record<string, boolean> = {};
  lastValid?: boolean;

  // reportValidity tells the parent whether the form can be saved, when that
  // changes. A required field shown only under conditions is left to the
  // form's own check on save.
  reportValidity = () => {
    const values: Record<string, any> = this.form.getValues() || {};
    const missing = (this.props.uiSchema || []).some(
      (p) =>
        p.validate?.required &&
        !p.disable &&
        !(p.conditions && p.conditions.length > 0) &&
        !p.subParameters?.length &&
        (values[p.jsonKey] === undefined || values[p.jsonKey] === null || values[p.jsonKey] === '')
    );
    const valid =
      !missing && !Object.values(this.exprErrors).some(Boolean) && !Object.values(this.childInvalid).some(Boolean);
    if (valid !== this.lastValid) {
      this.lastValid = valid;
      this.props.onValidityChange?.(valid);
    }
  };

  onRegisterForm = (key: string, form: Field) => {
    this.registerForm[key] = form;
  };

  onChangeAdvanced = (advanced: boolean) => {
    this.setState({ advanced: advanced });
  };

  // The upper component must set the values before init the UI Schema component.
  setValues = () => {
    const { value } = this.props;
    if (value) {
      this.form.setValues(value);
    }
  };

  // checkOne is the error the server finds in a param's expression, if any,
  // such as one evaluating to a string where an integer is expected.
  checkOne = (param: UIParam, value: any): Promise<string | undefined> => {
    const ex = this.props.expressions;
    if (!ex || !hasExpression(value)) {
      return Promise.resolve(undefined);
    }
    const kind = expressionKind(param);
    const check = ex.draft
      ? checkDraftExpression({ surface: ex.surface, value, kind })
      : checkExpression(ex.appName, {
          surface: ex.surface,
          value,
          kind,
          source: ex.source,
          component: ex.component,
          required: !!param.validate?.required,
          ...ex.step,
        });
    return check.then((res: any) => blockingIssue(res?.issues)?.message).catch(() => undefined);
  };

  latestCheck = latestByKey<string | undefined>();

  // checkExpressionRule reports the check of the newest value only: a field checks on every
  // keystroke, and the answers can arrive out of order.
  checkExpressionRule = (param: UIParam, value: any, callback: (error?: string) => void) => {
    this.latestCheck(param.jsonKey, this.checkOne(param, value), (error) => callback(error));
  };

  // checkExpressions checks every expressible param holding an expression, shown or
  // not: a param folded under Advanced is not in the form, but its value is saved.
  checkExpressions = async (): Promise<Record<string, string>> => {
    const values: Record<string, any> = { ...(this.props.value || {}), ...(this.form.getValues() || {}) };
    const params = (this.props.uiSchema || []).filter((p) => this.expressible(p) && hasExpression(values[p.jsonKey]));
    const errors = await Promise.all(params.map((p) => this.checkOne(p, values[p.jsonKey])));
    const out: Record<string, string> = {};
    params.forEach((p, i) => {
      if (errors[i]) {
        out[p.jsonKey] = errors[i] as string;
      }
    });
    return out;
  };

  checkTimer?: ReturnType<typeof setTimeout>;

  // refreshExpressionErrors re-checks the expressions shortly after the form
  // settles, for the validity the dialog's buttons follow.
  refreshExpressionErrors = () => {
    if (this.checkTimer) {
      clearTimeout(this.checkTimer);
    }
    this.checkTimer = setTimeout(() => {
      this.checkExpressions().then((errors) => {
        this.exprErrors = {};
        Object.keys(errors).forEach((key) => (this.exprErrors[key] = true));
        // An error folded under Advanced is shown, since the buttons wait on it.
        if (Object.keys(errors).length > 0 && !this.state.advanced) {
          this.setState({ advanced: true });
        }
        this.reportValidity();
      });
    }, 400);
  };

  componentWillUnmount() {
    if (this.checkTimer) {
      clearTimeout(this.checkTimer);
    }
  }

  // submitted says whether the form shows every error: once the page hosting
  // it has tried to save, as its own prop or, nested, the top form's.
  submitted = (): boolean => (this.context.nested ? this.context.submitted : !!this.props.submitted);

  // validate checks every field once the form is submitted. Before that it
  // checks only the fields changed, as a page validates its properties on
  // every change, and a field nobody has touched stays quiet.
  validate = (callback: (error?: string) => void) => {
    const names = this.submitted() ? undefined : Array.from(this.touched);
    if (names && names.length === 0) {
      callback(this.state.codeError ? 'ui schema validate failure' : undefined);
      return;
    }
    this.form.validate(names, (errors) => {
      const { codeError } = this.state;
      if (errors) {
        this.markErrorTabs(Object.keys(errors));
        callback('ui schema validate failure');
        return;
      }
      if (codeError) {
        callback('ui schema validate failure');
        return;
      }
      this.checkExpressions().then((errors) => {
        const keys = Object.keys(errors);
        this.markErrorTabs(keys);
        if (keys.length === 0) {
          callback();
          return;
        }
        // Show the params folded under Advanced, where an error may hide.
        if (!this.state.advanced) {
          this.setState({ advanced: true });
        }
        callback(errors[keys[0]]);
      });
    });
  };

  // expressible reports whether a param offers the ƒx toggle: a scalar widget,
  // in an application reading expressions, that the definition does not keep
  // literal.
  expressible = (param: UIParam) =>
    !!this.props.expressions?.env?.enabled &&
    !!this.props.expressions?.env?.optedIn &&
    param.style?.expression !== 'never' &&
    expressibleTypes.includes(param.uiType);

  // openedAsExpression records the params that opened holding an expression.
  // They stay in expression mode while it is edited, since the value passes
  // through text with no $( in it, until the toggle switches them back.
  openedAsExpression: Record<string, boolean> = {};

  inExpressionMode = (param: UIParam, initValue: any): boolean => {
    const chosen = this.state.expressionKeys[param.jsonKey];
    const opened = this.openedAsExpression[param.jsonKey];
    const current = this.form.getValue(param.jsonKey);
    const value = current === undefined ? initValue : current;
    const on = showsExpression({ expressible: this.expressible(param), chosen, opened, value });
    if (on && chosen === undefined && !opened) {
      this.openedAsExpression[param.jsonKey] = true;
      const typing = document.activeElement?.closest(`[data-param="${CSS.escape(param.jsonKey)}"]`);
      this.focusOnSwitch[param.jsonKey] = !!typing;
    }
    return on;
  };

  setExpressionMode = (param: UIParam, on: boolean) => {
    const v = this.form.getValue(param.jsonKey);
    if (on && v !== undefined && v !== null && v !== '' && typeof v !== 'string') {
      // A number or bool keeps its type as a whole expression.
      this.form.setValue(param.jsonKey, `$(${JSON.stringify(v)})`);
    }
    if (!on && typeof v === 'string' && v.indexOf('$(') > -1) {
      this.form.setValue(param.jsonKey, undefined);
    }
    if (!on) {
      delete this.exprErrors[param.jsonKey];
    }
    this.setState({ expressionKeys: { ...this.state.expressionKeys, [param.jsonKey]: on } }, () => {
      this.reportValidity();
      if (this.props.onChange) {
        this.props.onChange(this.form.getValues());
      }
    });
  };

  toggleExpression = (param: UIParam, active: boolean) => {
    this.focusOnSwitch[param.jsonKey] = !active;
    this.setExpressionMode(param, !active);
  };

  // focusOnSwitch records the params whose expression editor takes focus as it
  // mounts: one switched on with ƒx, or one typed into until it held a $(.
  focusOnSwitch: Record<string, boolean> = {};

  // expressionsToggle is the switch that lets the application read $( )
  // expressions, shown once, at the top of the outermost form.
  expressionsToggle = () => {
    const { expressions, parentScope } = this.props;
    if (!expressions?.env?.enabled || parentScope) {
      return null;
    }
    const on = !!expressions.env.optedIn;
    const held = !on && JSON.stringify(this.form.getValues() || {}).indexOf('$(') > -1;
    return (
      <div className="ui-schema-expressions-toggle">
        <span title="Let this application read $( ) CEL expressions in its properties, from its next deploy">
          Expressions
        </span>
        <Switch size="small" checked={on} onChange={(checked: boolean) => expressions.onOptIn(checked)} />
        {held && <div className="ui-schema-expressions-note">Expressions here will be read as plain text.</div>}
      </div>
    );
  };

  // oneOfOption is the branch a +ui:oneOf group shows: the one chosen here,
  // or else the one its value was written for.
  oneOfOption = (param: UIParam): GroupOption | undefined => {
    const options = param.subParameterGroupOption;
    if (!options || options.length === 0) {
      return undefined;
    }
    const chosen = options.find((o) => o.label === this.state.oneOfChoice[param.jsonKey]);
    return chosen || chosenOption(options, this.form.getValue(param.jsonKey));
  };

  // chooseOneOf switches a +ui:oneOf group to another branch, keeping only the
  // fields the two share.
  chooseOneOf = (param: UIParam, label: string) => {
    const option = (param.subParameterGroupOption || []).find((o) => o.label === label);
    if (!option) {
      return;
    }
    this.form.setValue(param.jsonKey, keepForOption(this.form.getValue(param.jsonKey), option));
    this.setState({ oneOfChoice: { ...this.state.oneOfChoice, [param.jsonKey]: label } }, () => {
      this.props.onChange?.(visibleValues(this.props.uiSchema, this.form.getValues(), this.conditionValue));
    });
  };

  // oneOfChooser offers a +ui:oneOf group's branches: the common ones as
  // buttons, the rarer ones under More.
  oneOfChooser = (param: UIParam, chosen: GroupOption, disabled: boolean) => {
    const { common, more } = splitOptions(param.subParameterGroupOption || []);
    const inMore = more.some((o) => o.label === chosen.label);
    return (
      <div className="ui-schema-one-of">
        <Radio.Group
          shape="button"
          disabled={disabled}
          value={inMore ? undefined : chosen.label}
          onChange={(v: any) => this.chooseOneOf(param, String(v))}
          dataSource={common.map((o) => ({ label: o.label, value: o.label }))}
        />
        {more.length > 0 && (
          <Select
            style={{ width: 180 }}
            className={inMore ? 'ui-schema-one-of-more chosen' : 'ui-schema-one-of-more'}
            disabled={disabled}
            placeholder={i18n.t('More')}
            value={inMore ? chosen.label : undefined}
            onChange={(v: string) => this.chooseOneOf(param, v)}
            dataSource={more.map((o) => ({ label: o.label, value: o.label }))}
            showSearch={searchable(more)}
            filter={matchesChoice}
          />
        )}
      </div>
    );
  };

  // conditionValue reads the field a condition names: in this form, in a
  // child object (`storage.kind`), or in an enclosing form (`../mode`).
  conditionValue = (jsonKey: string) => {
    let key = jsonKey;
    let scope: Scope | undefined = this.scope();
    while (key.startsWith('../')) {
      key = key.substring(3);
      scope = scope?.parent;
    }
    return scope ? getValue(key, scope.getValues()) : undefined;
  };

  scope = (): Scope => ({
    getValues: () => withDefaults(this.props.uiSchema, this.form.getValues()),
    parent: this.props.parentScope,
  });

  // inSections gathers the rendered params of each named section into one
  // collapsible panel, placed where the section's first param is.
  inSections = (uiSchema: UIParam[], items: Array<React.ReactElement | undefined>) => {
    const sections: Record<string, React.ReactElement[]> = {};
    uiSchema.forEach((param, i) => {
      const section = param.style?.section;
      if (section && items[i]) {
        (sections[section] = sections[section] || []).push(items[i] as React.ReactElement);
      }
    });
    const out: React.ReactNode[] = [];
    const placed = new Set<string>();
    uiSchema.forEach((param, i) => {
      const section = param.style?.section;
      if (!items[i]) {
        return;
      }
      if (!section) {
        out.push(items[i]);
        return;
      }
      if (placed.has(section)) {
        return;
      }
      placed.add(section);
      out.push(
        <div key={`section-${section}`} className="ui-schema-field ui-schema-wide ui-schema-section">
          <Collapse defaultExpandedKeys={[section]}>
            <Collapse.Panel key={section} title={section}>
              <div className="ui-schema-grid">{sections[section]}</div>
            </Collapse.Panel>
          </Collapse>
        </div>
      );
    });
    return out;
  };

  conditionAllowRender = (conditions?: ParamCondition[]) => conditionsHold(conditions, this.conditionValue);

  // tabbed says whether the form may draw tabs: only a page's top-level form does.
  tabbed = () => !this.context.nested && !this.props.inline && !this.props.disableRenderRow;

  // shownParams are the top-level params drawn as the form stands.
  shownParams = (): UIParam[] =>
    (this.props.uiSchema || []).filter(
      (p) => !p.disable && this.conditionAllowRender(p.conditions) && !hidesAsAdvanced(p, this.state.advanced)
    );

  activeTab = (tabs: FormTab[]): string =>
    tabs.some((t) => t.name === this.state.tab) ? (this.state.tab as string) : tabs[0].name;

  // markErrorTabs marks the tabs holding the params with errors. After a save
  // it also opens the first of them, unless the open tab holds one too.
  markErrorTabs = (keys: string[]) => {
    if (!this.tabbed()) {
      return;
    }
    const shown = this.shownParams();
    const tabs = formTabs(shown);
    if (tabs.length === 0) {
      return;
    }
    const marked = errorTabs(tabs, shown, keys);
    const open = this.activeTab(tabs);
    const tab = this.submitted() && marked.length > 0 && !marked.includes(open) ? marked[0] : open;
    if (tab !== open || marked.join() !== (this.state.errorTabs || []).join()) {
      this.setState({ tab, errorTabs: marked });
    }
  };

  // inTabs draws a top-level form as a row of tabs over one panel each. Every
  // panel stays mounted, hidden but for the open one, so a save still
  // validates the fields of the others. A section is a tab here, so its
  // fields sit in the panel without the section's own collapsible header.
  inTabs = (uiSchema: UIParam[], items: Array<React.ReactElement | undefined>, tabs: FormTab[]) => {
    const open = this.activeTab(tabs);
    const marked = this.state.errorTabs || [];
    const panels: Record<string, React.ReactElement[]> = {};
    uiSchema.forEach((param, i) => {
      const item = items[i];
      if (item) {
        const name = tabOf(param);
        (panels[name] = panels[name] || []).push(item);
      }
    });
    return (
      <div className="ui-schema-tabs">
        <div className="ui-schema-tablist" role="tablist">
          {tabs.map((t) => (
            <button
              key={t.name}
              type="button"
              role="tab"
              aria-selected={t.name === open}
              className={`ui-schema-tab${t.name === open ? ' active' : ''}${
                marked.includes(t.name) ? ' has-error' : ''
              }`}
              onClick={() => this.setState({ tab: t.name })}
            >
              {t.name === General ? i18n.t('General') : asWritten(i18n, t.name)}
              {t.required && <span className="ui-schema-tab-required">*</span>}
            </button>
          ))}
        </div>
        {tabs.map((t) => (
          <div
            key={t.name}
            role="tabpanel"
            className="ui-schema-grid"
            style={t.name === open ? undefined : { display: 'none' }}
          >
            {panels[t.name]}
          </div>
        ))}
      </div>
    );
  };

  renderDocumentURL = () => {
    const { definition } = this.props;
    if (definition) {
      switch (definition.type) {
        case 'component':
          return 'https://kubevela.net/docs/end-user/components/references#' + definition.name;
        case 'trait':
          return 'https://kubevela.net/docs/end-user/traits/references#' + definition.name;
        case 'policy':
          return 'https://kubevela.net/docs/end-user/policies/references#' + definition.name;
        case 'workflowstep':
          return 'https://kubevela.net/docs/end-user/workflow/built-in-workflow-defs#' + definition.name;
      }
    }
    return;
  };

  renderCodeEdit = () => {
    const { value, onChange, definition } = this.props;
    const { codeError } = this.state;
    const codeID = uuid();
    let yamlValue = yaml.dump(value);
    if (yamlValue == '{}\n') {
      yamlValue = '';
    }
    return (
      <div style={{ width: '100%' }}>
        <If condition={codeError}>
          <span style={{ color: 'red' }}>{codeError}</span>
        </If>
        <If condition={definition}>
          <p>
            Refer to the document:
            <a style={{ marginLeft: '8px' }} target="_blank" href={this.renderDocumentURL()} rel="noopener noreferrer">
              click here
            </a>
          </p>
        </If>
        <div id={codeID} className="guide-code">
          <DefinitionCode
            value={yamlValue}
            onBlurEditor={(v) => {
              if (onChange) {
                try {
                  const valueObj = yaml.load(v);
                  onChange(valueObj);
                  this.setState({ codeError: '' });
                } catch (err) {
                  this.setState({ codeError: 'Please input a valid yaml config:' + err });
                }
              }
            }}
            id={codeID + '-code'}
            containerId={codeID}
            language={'yaml'}
            readOnly={false}
          />
        </div>
      </div>
    );
  };

  render() {
    const { advanced } = this.state;
    const { uiSchema, inline, disableRenderRow, value, mode, enableCodeEdit } = this.props;
    if (!uiSchema || enableCodeEdit) {
      return this.renderCodeEdit();
    }
    // The Advanced switch shows when a field it folds away is there to fold.
    const hasAdvanced = uiSchema.some(
      (param) => !param.disable && param.style?.advanced && this.conditionAllowRender(param.conditions)
    );

    const items = uiSchema.map((param) => {
      const init = this.form.init;
      const required = param.validate && param.validate.required;
      if (param.disable) {
        return;
      }
      // Determine whether to continue rendering according to conditions.
      if (!this.conditionAllowRender(param.conditions)) {
        return;
      }

      if (hidesAsAdvanced(param, advanced)) {
        return;
      }

      // validator checks a nested form. Before a save, its own fields check
      // themselves as they change, so the others it holds stay quiet.
      const validator = (rule: Rule, v: any, callback: (error?: string) => void) => {
        if (this.registerForm[param.jsonKey] && !this.submitted()) {
          callback();
          return;
        }
        if (this.registerForm[param.jsonKey]) {
          this.registerForm[param.jsonKey].validate((errors: any) => {
            if (errors) {
              callback(`param ${param.jsonKey} validate failure`);
            }
            callback();
          });
        } else if (required) {
          callback(`param ${param.jsonKey} is required`);
        } else {
          callback();
        }
      };

      const description = param.description && asWritten(i18n, param.description);
      const label = param.label && asWritten(i18n, param.label);
      // descriptionBlock is the field's description, with a Learn more link to
      // the page its +ui:docs hint names.
      const docs = docsLink(param.style?.docs);
      const descriptionBlock = (
        <Description
          html={replaceUrl(description || '')}
          docs={
            docs && (
              <a className="ui-schema-docs" href={docs} target="_blank" rel="noopener noreferrer">
                {i18n.t('Learn more')}
              </a>
            )
          }
        />
      );
      // generated adds the Generate button of a +ui:generate hint to an
      // input's bound props, writing through the field's own onChange.
      const generate = param.style?.generate;
      const generated = (bound: any) =>
        generatable(generate)
          ? {
              ...bound,
              addonAfter: (
                <GenerateValue kind={generate} disabled={disableEdit} onValue={(v: string) => bound.onChange(v)} />
              ),
            }
          : bound;
      let initValue = value && value[param.jsonKey];
      if (initValue === undefined) {
        initValue = param.validate?.defaultValue;
      }
      // A field that requires an addon not enabled is disabled, its label
      // linking to the addon.
      const needs = paramMissingAddon(param, this.state.enabledAddons, this.props.providedAddons);
      const disableEdit = !!needs || immutableLocked(param, mode, this.props.deployed, this.stored);
      // A stored or default value whose choice needs an addon not enabled is
      // refused, so the form never submits what KubeVela can't run.
      const choiceRule: Rule = {
        validator: (rule: Rule, v: any, callback: (error?: string) => void) => {
          const addon = choiceMissingAddon(param, v, this.state.enabledAddons, this.props.providedAddons);
          callback(addon ? requiresAddonReason(addon) : undefined);
        },
      };
      // An immutable field is disabled when editing, as KubeVela refuses to change
      // it once deployed; a lock beside its label says so on hover.
      const fieldLabel: React.ReactNode = needs ? (
        <span className="ui-schema-locked-label">
          {label}
          <RequiresAddonNote addon={needs} />
        </span>
      ) : disableEdit ? (
        <span className="ui-schema-locked-label">
          {label}
          <Balloon.Tooltip trigger={<AiOutlineLock className="ui-schema-lock" />} align="t">
            {i18n.t('Cannot be changed once deployed')}
          </Balloon.Tooltip>
        </span>
      ) : (
        label
      );
      // shownLabel is the label of a widget with no lock of its own.
      const shownLabel: React.ReactNode = needs ? fieldLabel : label;
      const getGroup = (children?: React.ReactNode) => {
        return (
          <Group
            hasToggleIcon
            description={descriptionBlock}
            title={shownLabel}
            disableAddon={!!needs}
            closed={true}
            required={required}
            field={this.form}
            jsonKey={param.jsonKey || ''}
            propertyValue={this.props.value}
            onChange={(values) => {
              if (this.props.onChange) {
                this.props.onChange(values);
              }
            }}
          >
            <Form.Item required={required} disabled={disableEdit} key={param.jsonKey}>
              <>{children}</>
            </Form.Item>
          </Group>
        );
      };

      // item draws the param as uiType, its own unless that is one this VelaUX
      // does not know.
      const item = (uiType: string = param.uiType): React.ReactNode => {
        if (isOptionsSource(param.style?.optionsFrom)) {
          return (
            <Form.Item
              required={required}
              labelAlign="left"
              label={shownLabel}
              key={param.jsonKey}
              extra={descriptionBlock}
            >
              <OptionsFromSelect
                source={param.style?.optionsFrom || ''}
                multiple={takesSeveral(param)}
                appName={this.props.expressions?.appName}
                addon={this.props.addon}
                disabled={disableEdit}
                placeholder={param.style?.placeholder}
                {...init(param.jsonKey, {
                  initValue: initValue,
                  rules: convertRule(param.validate),
                })}
              />
            </Form.Item>
          );
        }
        if (isSwitchMap(param)) {
          return getGroup(
            <SwitchMap
              disabled={disableEdit}
              named={param.subParameters}
              additional={param.uiType === 'KV' || !!param.additional}
              {...init(param.jsonKey, {
                initValue: initValue,
                rules: convertRule(param.validate),
              })}
            />
          );
        }
        switch (uiType) {
          case 'Switch':
            const getDefaultSwitchValue = (validate: any) => {
              if (validate.required === true) {
                return false;
              }
              return;
            };
            const switchResult = init(param.jsonKey, {
              initValue: initValue || getDefaultSwitchValue(param.validate),
              rules: [...convertRule(param.validate), choiceRule],
            });
            // A switch whose on needs an addon can't be turned on until it is
            // enabled; one already on can still be turned off.
            const onNeeds = switchResult.value
              ? undefined
              : choiceMissingAddon(param, true, this.state.enabledAddons, this.props.providedAddons);
            return (
              <Form.Item
                className="switch-container"
                required={required}
                key={param.jsonKey}
                label={
                  <span title={description}>
                    {onNeeds ? (
                      <span className="ui-schema-locked-label">
                        {label}
                        <RequiresAddonNote addon={onNeeds} />
                      </span>
                    ) : (
                      fieldLabel
                    )}
                  </span>
                }
                extra={descriptionBlock}
              >
                <Switch
                  disabled={disableEdit || !!onNeeds}
                  id={switchResult.id}
                  onChange={switchResult.onChange}
                  size="medium"
                  checked={switchResult.value ? true : false}
                />
              </Form.Item>
            );
          case 'Input':
            return (
              <Form.Item
                required={required}
                labelAlign="left"
                label={fieldLabel}
                key={param.jsonKey}
                extra={descriptionBlock}
              >
                <Input
                  disabled={disableEdit}
                  autoComplete="off"
                  placeholder={param.style?.placeholder}
                  {...generated(
                    init(param.jsonKey, {
                      initValue: initValue,
                      rules: convertRule(param.validate),
                    })
                  )}
                />
              </Form.Item>
            );
          case 'Suggest':
            return (
              <Form.Item
                required={required}
                labelAlign="left"
                label={shownLabel}
                key={param.jsonKey}
                extra={descriptionBlock}
              >
                <Select.AutoComplete
                  disabled={disableEdit}
                  hasClear
                  style={{ width: '100%' }}
                  locale={locale().Select}
                  placeholder={param.style?.placeholder}
                  dataSource={labelledOptions(param, param.validate?.options || []).map((o) => ({
                    label: o.label,
                    value: o.value,
                  }))}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: convertRule(param.validate),
                  })}
                />
              </Form.Item>
            );
          // TextArea is a string written over several lines: a PEM bundle, a
          // prompt, a template. `+ui:type=TextArea` asks for it.
          case 'TextArea':
            return (
              <Form.Item
                required={required}
                labelAlign="left"
                label={fieldLabel}
                key={param.jsonKey}
                extra={descriptionBlock}
              >
                <Input.TextArea
                  disabled={disableEdit}
                  autoHeight={{ minRows: 4, maxRows: 16 }}
                  placeholder={param.style?.placeholder}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: convertRule(param.validate),
                  })}
                />
              </Form.Item>
            );
          case 'Password':
            return (
              <Form.Item
                required={required}
                labelAlign="left"
                label={fieldLabel}
                key={param.jsonKey}
                extra={descriptionBlock}
              >
                <Input
                  disabled={disableEdit}
                  htmlType="password"
                  autoComplete="off"
                  {...generated(
                    init(param.jsonKey, {
                      initValue: initValue,
                      rules: convertRule(param.validate),
                    })
                  )}
                />
              </Form.Item>
            );
          case 'Select': {
            const choices = choiceOptions(
              param,
              labelledOptions(param, param.validate?.options || []),
              this.state.enabledAddons,
              this.props.providedAddons || [],
              requiresAddonReason
            );
            return (
              <Form.Item
                required={required}
                labelAlign="left"
                label={fieldLabel}
                key={param.jsonKey}
                extra={descriptionBlock}
              >
                {isInstallWithField(param.jsonKey) ? (
                  <InstallWithChoice
                    disabled={disableEdit}
                    {...init(param.jsonKey, {
                      initValue: initValue,
                      rules: convertRule(param.validate),
                    })}
                    options={param.validate && param.validate.options}
                  />
                ) : (
                  <Select
                    disabled={disableEdit}
                    locale={locale().Select}
                    {...init(param.jsonKey, {
                      initValue: initValue,
                      rules: [...convertRule(param.validate), choiceRule],
                    })}
                    dataSource={choices}
                    showSearch={searchable(choices)}
                    filter={matchesChoice}
                  />
                )}
              </Form.Item>
            );
          }
          case 'Number':
            return (
              <Form.Item
                labelAlign="left"
                required={required}
                label={fieldLabel}
                key={param.jsonKey}
                extra={descriptionBlock}
              >
                <Input
                  disabled={disableEdit}
                  placeholder={param.style?.placeholder}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: convertRule(param.validate),
                  })}
                  htmlType="number"
                />
              </Form.Item>
            );
          case 'ImageInput':
            const imagePullSecretsValue = value && value.imagePullSecrets;
            const initResult = init('imagePullSecrets', {
              initValue: imagePullSecretsValue,
              rules: [],
            });
            return (
              <ImageInput
                label={label}
                key={param.jsonKey}
                required={required || false}
                disabled={disableEdit}
                {...init(param.jsonKey, {
                  initValue: initValue,
                  rules: [
                    {
                      required: true,
                      pattern: checkImageName,
                      message: 'Please enter a valid image name',
                    },
                  ],
                })}
                secretValue={initResult.value}
                onSecretChange={initResult.onChange}
                secretID={initResult.id}
              />
            );
          case 'HelmChartSelect':
            return (
              <Form.Item required={required} label={fieldLabel} extra={descriptionBlock} key={param.jsonKey}>
                <HelmChartSelect
                  disabled={disableEdit}
                  helm={this.props.value}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        required: true,
                        pattern: checkImageName,
                        message: 'Please select a chart',
                      },
                    ],
                  })}
                />
              </Form.Item>
            );
          case 'HelmChartVersionSelect':
            return (
              <Form.Item required={required} label={fieldLabel} extra={descriptionBlock} key={param.jsonKey}>
                <HelmChartVersionSelect
                  disabled={disableEdit}
                  helm={this.props.value}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        required: true,
                        pattern: checkImageName,
                        message: 'Please select a chart version',
                      },
                    ],
                  })}
                />
              </Form.Item>
            );
          case 'HelmRepoSelect':
            return (
              <Form.Item required={required} label={fieldLabel} extra={descriptionBlock} key={param.jsonKey}>
                <HelmRepoSelect
                  disabled={disableEdit}
                  helm={this.props.value}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        required: true,
                        pattern: checkImageName,
                        message: 'Please select or input a helm repo',
                      },
                    ],
                  })}
                  onChangeSecretRef={(secretName: string) => {
                    this.form.setValue('secretRef', secretName);
                  }}
                />
              </Form.Item>
            );
          case 'KV':
            const children = (
              <KV
                disabled={disableEdit}
                {...init(param.jsonKey, {
                  initValue: initValue,
                  rules: convertRule(param.validate),
                })}
                key={param.jsonKey}
                additional={param.additional}
                additionalParameter={param.additionalParameter}
              />
            );
            return getGroup(children);
          case 'HelmValues':
            return getGroup(
              <HelmValues
                disabled={disableEdit}
                {...init(param.jsonKey, {
                  initValue: initValue,
                  rules: convertRule(param.validate),
                })}
                key={param.jsonKey}
                helm={this.props.value}
                additional={param.additional}
                additionalParameter={param.additionalParameter}
              />
            );
          case 'Strings':
            return getGroup(
              <Strings
                disabled={disableEdit}
                key={param.jsonKey}
                {...init(param.jsonKey, {
                  initValue: initValue,
                  rules: convertRule(param.validate),
                })}
              />
            );
          case 'Numbers':
            return getGroup(
              <Numbers
                disabled={disableEdit}
                key={param.jsonKey}
                {...init(param.jsonKey, {
                  initValue: initValue,
                  rules: convertRule(param.validate),
                })}
              />
            );
          case 'SecretSelect':
            return (
              <Form.Item
                labelAlign="left"
                required={required}
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <OptionsFromSelect
                  source={secretSource}
                  freeText
                  appName={this.props.expressions?.appName}
                  disabled={disableEdit}
                  placeholder={i18n.t('Please select a config or input a secret name').toString()}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: convertRule(param.validate),
                  })}
                />
              </Form.Item>
            );
          case 'SecretKeySelect':
            return (
              <Form.Item
                required={required}
                labelAlign="left"
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <SecretKeySelect
                  disabled={disableEdit}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: convertRule(param.validate),
                  })}
                />
              </Form.Item>
            );
          case 'CPUNumber':
            return (
              <Form.Item
                required={required}
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <CPUNumber
                  disabled={disableEdit}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        required: required,
                        min: 0,
                        message: 'Please enter a valid cpu request number',
                      },
                    ],
                  })}
                />
              </Form.Item>
            );
          case 'MemoryNumber':
            return (
              <Form.Item
                required={required}
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <MemoryNumber
                  disabled={disableEdit}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        required: required,
                        min: 0,
                        message: 'Please enter a valid memory request number',
                      },
                    ],
                  })}
                />
              </Form.Item>
            );
          case 'CPU':
          case 'Memory':
            const kind = param.uiType === 'CPU' ? 'cpu' : 'memory';
            return (
              <Form.Item
                required={required}
                labelAlign="left"
                label={fieldLabel}
                extra={descriptionBlock}
                key={param.jsonKey}
              >
                <QuantityInput
                  kind={kind}
                  disabled={disableEdit}
                  placeholder={param.style?.placeholder}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      ...(required ? [{ required: true, message: 'This field is required.' }] : []),
                      {
                        validator: (rule: Rule, v: any, callback: (error?: string) => void) =>
                          callback(checkQuantity(v, kind)),
                      },
                    ],
                  })}
                />
              </Form.Item>
            );
          case 'Duration':
          case 'Cron':
            const scheduleKind = param.uiType === 'Cron' ? 'cron' : 'duration';
            return (
              <Form.Item
                required={required}
                labelAlign="left"
                label={fieldLabel}
                extra={descriptionBlock}
                key={param.jsonKey}
              >
                <ScheduleInput
                  kind={scheduleKind}
                  disabled={disableEdit}
                  placeholder={param.style?.placeholder}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      ...convertRule(param.validate),
                      {
                        validator: (rule: Rule, v: any, callback: (error?: string) => void) =>
                          callback(scheduleKind === 'cron' ? checkCron(v) : checkDuration(v)),
                      },
                    ],
                  })}
                />
              </Form.Item>
            );
          case 'DiskNumber':
            return (
              <Form.Item
                required={required}
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <DiskNumber
                  disabled={disableEdit}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        required: required,
                        min: 0,
                        message: 'Please enter a valid disk size',
                      },
                    ],
                  })}
                />
              </Form.Item>
            );
          case 'Group':
            if (param.subParameters && param.subParameters.length > 0) {
              const oneOf = this.oneOfOption(param);
              return (
                <Group
                  key={param.jsonKey}
                  hasToggleIcon
                  description={descriptionBlock}
                  title={shownLabel}
                  disableAddon={!!needs}
                  closed={true}
                  required={required && !alwaysOn(param)}
                  alwaysShow={alwaysOn(param)}
                  emptyValue={{}}
                  field={this.form}
                  jsonKey={param.jsonKey || ''}
                  propertyValue={this.props.value}
                  onChange={(values) => {
                    if (this.props.onChange) {
                      this.props.onChange(values);
                    }
                  }}
                >
                  {oneOf && this.oneOfChooser(param, oneOf, disableEdit)}
                  <UISchema
                    key={oneOf ? `${param.jsonKey}-${oneOf.label}` : param.jsonKey}
                    {...init(param.jsonKey, {
                      initValue: initValue,
                      rules: [
                        {
                          validator: validator,
                        },
                      ],
                    })}
                    registerForm={(form: Field) => {
                      this.onRegisterForm(param.jsonKey, form);
                    }}
                    onValidityChange={(valid: boolean) => {
                      this.childInvalid[param.jsonKey] = !valid;
                      this.reportValidity();
                    }}
                    uiSchema={
                      oneOf
                        ? optionParams(param.subParameters, oneOf, param.subParameterGroupOption || [])
                        : param.subParameters
                    }
                    parentScope={this.scope()}
                    expressions={this.props.expressions}
                    providedAddons={this.props.providedAddons}
                    addon={this.props.addon}
                    mode={this.props.mode}
                    deployed={this.props.deployed}
                  />
                </Group>
              );
            }
            return <div />;
          case 'Structs':
            if (param.subParameters && param.subParameters.length > 0) {
              return getGroup(
                <Structs
                  key={param.jsonKey}
                  label={label}
                  param={param.subParameters}
                  parameterGroupOption={param.subParameterGroupOption}
                  parentScope={this.scope()}
                  expressions={this.props.expressions}
                  format={param.style?.format}
                  rowKey={param.style?.rowKey}
                  itemLabel={param.style?.itemLabel}
                  registerForm={(form: Field) => {
                    this.onRegisterForm(param.jsonKey, form);
                  }}
                  mode={this.props.mode}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        validator: validator,
                        message: `Please check ${label} config`,
                      },
                    ],
                  })}
                />
              );
            }
            // Items without fields of their own are maps, such as
            // [...{[string]: string}]: one set of key-value rows each.
            return getGroup(
              <KVList
                key={param.jsonKey}
                disabled={disableEdit}
                additionalParameter={param.additionalParameter}
                {...init(param.jsonKey, {
                  initValue: initValue,
                  rules: convertRule(param.validate),
                })}
              />
            );
          case 'StructMap':
            if (param.subParameters && param.subParameters.length > 0) {
              return getGroup(
                <StructMap
                  key={param.jsonKey}
                  label={label}
                  param={param.subParameters}
                  parentScope={this.scope()}
                  expressions={this.props.expressions}
                  format={param.style?.format}
                  registerForm={(form: Field) => {
                    this.onRegisterForm(param.jsonKey, form);
                  }}
                  mode={this.props.mode}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        validator: validator,
                        message: `Please check ${label} config`,
                      },
                    ],
                  })}
                />
              );
            }
            return <div />;
          case 'Ignore':
            if (param.subParameters && param.subParameters.length > 0) {
              return (
                <UISchema
                  uiSchema={param.subParameters}
                  providedAddons={this.props.providedAddons}
                  addon={this.props.addon}
                  registerForm={(form: Field) => {
                    this.onRegisterForm(param.jsonKey, form);
                  }}
                  onValidityChange={(valid: boolean) => {
                    this.childInvalid[param.jsonKey] = !valid;
                    this.reportValidity();
                  }}
                  inline={inline}
                  parentScope={this.scope()}
                  expressions={this.props.expressions}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        validator: validator,
                      },
                    ],
                  })}
                  deployed={this.props.deployed}
                  mode={this.props.mode}
                />
              );
            }
            return <div />;
          case 'K8sObjectsCode':
            return (
              <Form.Item
                required={required}
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <K8sObjectsCode
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        required: required,
                        message: 'Please enter a valid kubernetes resource yaml code',
                      },
                    ],
                  })}
                />
              </Form.Item>
            );
          case 'YAML':
            return (
              <Form.Item
                required={required}
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <YAMLCode
                  disabled={disableEdit}
                  onError={(error) => {
                    this.yamlErrors[param.jsonKey] = error;
                  }}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      ...convertRule(param.validate),
                      {
                        validator: (rule: Rule, v: any, callback: (error?: string) => void) => {
                          callback(this.yamlErrors[param.jsonKey] ? 'Fix the YAML above to save it.' : undefined);
                        },
                      },
                    ],
                  })}
                />
              </Form.Item>
            );
          case 'PolicySelect':
            return (
              <Form.Item
                labelAlign="left"
                required={required}
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <PolicySelect
                  disabled={disableEdit}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: convertRule(param.validate),
                  })}
                />
              </Form.Item>
            );
          case 'ComponentSelect':
            return (
              <Form.Item
                labelAlign="left"
                required={required}
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <ComponentSelect
                  disabled={disableEdit}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: convertRule(param.validate),
                  })}
                />
              </Form.Item>
            );
          case 'ComponentPatches':
            return (
              <Form.Item
                labelAlign="left"
                required={required}
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <ComponentPatches
                  disabled={disableEdit}
                  registerForm={(form: Field) => {
                    this.onRegisterForm(param.jsonKey, form);
                  }}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: [
                      {
                        validator: validator,
                      },
                    ],
                  })}
                />
              </Form.Item>
            );
          case 'CertBase64':
            return (
              <Form.Item
                labelAlign="left"
                required={required}
                label={fieldLabel}
                extra={descriptionBlock}
                disabled={disableEdit}
                key={param.jsonKey}
              >
                <CertBase64
                  disabled={disableEdit}
                  {...init(param.jsonKey, {
                    initValue: initValue,
                    rules: convertRule(param.validate),
                  })}
                />
              </Form.Item>
            );
          default:
            if (uiType !== param.uiType) {
              return;
            }
            return item(fallbackUIType(param, initValue));
        }
      };
      const expressible = !needs && this.expressible(param);
      const inExpression = this.inExpressionMode(param, initValue);
      const expressionItem = () => (
        <Form.Item
          required={required}
          labelAlign="left"
          label={shownLabel}
          key={param.jsonKey}
          extra={descriptionBlock}
        >
          <ExpressionEditor
            appName={this.props.expressions?.appName || ''}
            surface={this.props.expressions?.surface || ''}
            source={this.props.expressions?.source}
            component={this.props.expressions?.component}
            step={this.props.expressions?.step}
            draft={this.props.expressions?.draft}
            reserve={fxWidth}
            autoFocus={!!this.focusOnSwitch[param.jsonKey]}
            env={this.props.expressions?.env}
            kind={expressionKind(param)}
            required={!!param.validate?.required}
            disabled={disableEdit}
            onStatus={(error: boolean) => {
              this.exprErrors[param.jsonKey] = error;
              this.reportValidity();
            }}
            {...init(param.jsonKey, {
              initValue: initValue,
              rules: [
                ...(required ? [{ required: true, message: 'This field is required.' }] : []),
                {
                  validator: (rule: any, value: any, callback: (error?: string) => void) =>
                    this.checkExpressionRule(param, value, callback),
                },
              ],
            })}
          />
        </Form.Item>
      );
      return (
        <div
          key={param.jsonKey}
          className={`ui-schema-field ${isShort(param) ? 'ui-schema-short' : 'ui-schema-wide'}${
            expressible ? ' ui-schema-expressible' : ''
          }`}
          data-param={param.jsonKey}
        >
          {expressible && (
            <span
              className={`ui-schema-fx${inExpression ? ' active' : ''}`}
              title={inExpression ? 'Write a value instead' : 'Write a $( ) expression'}
              onClick={() => this.toggleExpression(param, inExpression)}
            >
              ƒx
            </span>
          )}
          {inExpression ? expressionItem() : item()}
        </div>
      );
    });
    const tabs = this.tabbed() ? formTabs(uiSchema.filter((param, i) => !!items[i])) : [];
    return (
      <FormFrameContext.Provider value={{ nested: true, submitted: this.submitted() }}>
        <Form field={this.form} className="ui-schema-container">
          <If condition={disableRenderRow}>{items}</If>
          <If condition={!disableRenderRow}>
            {this.expressionsToggle()}
            {tabs.length > 0 ? (
              this.inTabs(uiSchema, items, tabs)
            ) : (
              <div className="ui-schema-grid">{this.inSections(uiSchema, items)}</div>
            )}
            <If condition={hasAdvanced}>
              <Divider />
              <div className="ui-schema-advanced-toggle">
                <Switch onChange={this.onChangeAdvanced} size="small" checked={advanced} />
                <span className="ui-schema-advanced-label">
                  <Translation>Advanced Parameters</Translation>
                </span>
              </div>
            </If>
          </If>
        </Form>
      </FormFrameContext.Provider>
    );
  }
}

export default UISchema;
