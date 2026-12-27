import { Button, Message, Select } from '@alifd/next';
import React from 'react';
import type { AddonConfigTemplate, AddonRef, TargetCluster } from '@velaux/data';

import { getClusterList } from '../../api/cluster';
import { getAddonConfigTemplates } from '../../api/addons';
import { getApplicationDetails, getApplicationEnvbinding } from '../../api/application';
import {
  applyProjectConfigDistribution,
  getConfigs,
  getProjectConfigDistributions,
  getProjectConfigs,
} from '../../api/config';
import { getEnvs } from '../../api/env';
import { getChartVersions } from '../../api/repository';
import { chartPrefix, chartSource, matchingVersions, versionOptions } from '../../utils/chartSource';
import {
  distributionName,
  distributionRefusal,
  distributionTargets,
  reachesAll,
  targetNamespaces,
} from '../../utils/configDistribution';
import {
  addonTemplate,
  configList,
  configScope,
  creatableTemplates,
  listedConfig,
  listedTemplates,
  mergeConfigs,
  ownConfigs,
} from '../../utils/configSource';
import i18n from '../../i18n';
import { locale } from '../../utils/locale';
import Permission from '../../components/Permission';
import { Translation } from '../../components/Translation';
import CreateConfigDialog from '../../pages/Configs/components/CreateConfigDialog';

import AddonCredentialDialog from './AddonCredentialDialog';

type Props = {
  id?: string;
  value?: any;
  onChange?: (value: any) => void;
  disabled?: boolean;
  placeholder?: string;
  // source names where the choices come from:
  // configs:<template>[,<template>...][;scope=<scope>], clusters, envs, or
  // chart:<repoURL>/<chart> for a chart's versions.
  source: string;
  // multiple takes any number of the choices, as a list.
  multiple?: boolean;
  // appName is the application the form edits, whose project a configs
  // source reads.
  appName?: string;
  // freeText keeps a typed value that names no Config, for a field that takes
  // any Secret; a configs source then lists only an application's Configs.
  freeText?: boolean;
  // addon is the addon version the form enables. A template the source names
  // that it ships, and the cluster lacks, makes a Secret from its own copy.
  addon?: AddonRef;
};

type State = {
  options: Array<{ label: string; value: string }>;
  loading: boolean;
  // refused is set when the list could not be read, so the value is typed.
  refused?: boolean;
  // project is the project a configs source reads, none for the shared ones,
  // and projectNamespace the namespace its Configs live in.
  project?: string;
  projectNamespace?: string;
  creating?: boolean;
  // addonTemplate is the addon's own copy of the template + New makes from,
  // and made the Secrets made from it here, which no Config list holds yet.
  addonTemplate?: AddonConfigTemplate;
  made?: string[];
};

type Named = { name: string; alias?: string };

type ChartVersions = { versions?: Array<{ version: string }> };

// optionsSources are the sources an optionsFrom hint may name.
export const optionsSources = ['configs:', 'clusters', 'envs', chartPrefix];

// secretSource offers any of an application's Configs for a field naming a
// Secret, beside a name typed by hand.
export const secretSource = 'configs:';

export function isOptionsSource(source?: string): boolean {
  return !!source && optionsSources.some((s) => (s.endsWith(':') ? source.startsWith(s) : source === s));
}

// OptionsFromSelect offers the names of existing objects, read when the form
// opens, as the choices for a parameter.
class OptionsFromSelect extends React.Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { options: [], loading: true };
  }

  componentDidMount() {
    this.load();
  }

  load = async () => {
    const { source } = this.props;
    let items: Named[] = [];
    try {
      const chart = chartSource(source);
      if (chart?.listable) {
        const res: ChartVersions = await getChartVersions({
          url: chart.repoURL,
          repoType: 'helm',
          chart: chart.chart,
          customError: true,
        });
        items = versionOptions(res?.versions || [], '').map((v) => ({ name: v }));
      } else if (source.startsWith('configs:')) {
        const [configs] = await Promise.all([this.loadConfigs(source), this.loadAddonTemplate(source)]);
        items = configs.concat(
          (this.state.made || []).filter((m) => !configs.some((c) => c.name === m)).map((m) => ({ name: m }))
        );
      } else if (source === 'clusters') {
        const res: any = await getClusterList({});
        items = res?.clusters || [];
      } else if (source === 'envs') {
        const res: any = await getEnvs({});
        items = res?.envs || [];
      }
    } finally {
      this.setState({
        options: items.map((i) => ({ label: i.alias || i.name, value: i.name })),
        loading: false,
      });
    }
  };

  loadConfigs = async (source: string): Promise<Named[]> => {
    try {
      let project: string | undefined;
      let projectNamespace: string | undefined;
      if (this.props.appName && configScope(source) !== 'shared') {
        const app: any = await getApplicationDetails({ name: this.props.appName, customError: true });
        project = app?.project?.name;
        projectNamespace = app?.project?.namespace;
      }
      const where = configList(configScope(source), project);
      this.setState({ project: where.project, projectNamespace });
      if (this.props.freeText && !where.project) {
        return [];
      }
      const lists = await Promise.all(
        listedTemplates(source).map((template) =>
          where.project
            ? getProjectConfigs({ projectName: where.project, template, customError: true }).then((res: any) =>
                ownConfigs(res?.configs || [])
              )
            : getConfigs(template, true).then((res: any) => res?.configs || [])
        )
      );
      return mergeConfigs(lists);
    } catch {
      this.setState({ refused: true });
      return [];
    }
  };

  loadAddonTemplate = async (source: string) => {
    const { addon } = this.props;
    if (!addon?.name) {
      return;
    }
    try {
      const shipped = await getAddonConfigTemplates(addon);
      this.setState({ addonTemplate: addonTemplate(source, shipped || []) });
    } catch {
      this.setState({ addonTemplate: undefined });
    }
  };

  // madeSecret selects a Secret just made from the addon's template.
  madeSecret = (name: string) => {
    this.setState((state) => ({ creating: false, made: (state.made || []).concat(name) }), this.load);
    this.props.onChange?.(this.adding(name));
  };

  // adding is the value once name is chosen: added to a list, else in place of the value.
  adding = (name: string) => {
    const { multiple, value } = this.props;
    return multiple ? (Array.isArray(value) ? value : []).concat(name) : name;
  };

  // created selects a config just made from the picker, once listed.
  created = (name?: string) => {
    this.setState({ creating: false });
    this.load();
    if (name) {
      this.pick(this.adding(name), name);
    }
  };

  // pick sets the value. Each namespace-scoped Config it names, listed or just
  // made (made), is also sent to the application's targets, so its Secret is
  // there when the application runs.
  pick = (value: any, made?: string) => {
    if (this.props.onChange) {
      this.props.onChange(value);
    }
    if (configScope(this.props.source) !== 'namespace') {
      return;
    }
    const names: any[] = Array.isArray(value) ? value : [value];
    names
      .filter((name) => name === made || listedConfig(name, this.state.options))
      .forEach((name) => this.distribute(name));
  };

  distribute = async (name: string) => {
    const { appName } = this.props;
    const { project, projectNamespace } = this.state;
    if (!appName || !project || !projectNamespace) {
      return;
    }
    let targets: TargetCluster[] = [];
    try {
      const [envs, dists]: any[] = await Promise.all([
        getApplicationEnvbinding({ appName }),
        getProjectConfigDistributions({ projectName: project, customError: true }),
      ]);
      const existing = (dists?.distributions || []).find((d: any) => d.name === distributionName(name));
      targets = distributionTargets(envs?.envBindings || [], existing);
      if (targets.length === 0 || reachesAll(targets, existing)) {
        return;
      }
      await applyProjectConfigDistribution(
        project,
        { name: distributionName(name), targets, configs: [{ name, namespace: projectNamespace }] },
        true
      );
      Message.success(i18n.t('The config is sent to the application targets').toString());
    } catch (err) {
      const namespaces = targetNamespaces(targets);
      if (distributionRefusal(err) === 'restricted') {
        Message.warning({
          content: i18n
            .t(
              "This cluster restricts ref-objects, so VelaUX can't copy the Config to {{namespaces}}. Ask a platform admin, or create the Config in {{namespaces}}.",
              { namespaces }
            )
            .toString(),
          duration: 10000,
        });
        return;
      }
      Message.warning(
        i18n
          .t('The config could not be sent to the application targets; distribute it from the project Configs')
          .toString()
      );
    }
  };

  render() {
    const { source } = this.props;
    if (!source.startsWith('configs:')) {
      return this.picker();
    }
    const { project, creating, addonTemplate: shipped } = this.state;
    const { addon } = this.props;
    if (addon && shipped) {
      return (
        <div style={{ display: 'flex', gap: 8 }}>
          <div style={{ flex: 1, minWidth: 0 }}>{this.picker()}</div>
          <Permission request={{ resource: `addon:${addon.name}`, action: 'enable' }} project={''}>
            <Button disabled={this.props.disabled} onClick={() => this.setState({ creating: true })}>
              {'+\u00a0'}
              <Translation>New</Translation>
            </Button>
          </Permission>
          {creating && (
            <AddonCredentialDialog
              addon={addon}
              template={shipped}
              name={typeof this.props.value === 'string' ? this.props.value : undefined}
              onSuccess={this.madeSecret}
              onClose={() => this.setState({ creating: false })}
            />
          )}
        </div>
      );
    }
    return (
      <div style={{ display: 'flex', gap: 8 }}>
        <div style={{ flex: 1, minWidth: 0 }}>{this.picker()}</div>
        <Permission
          request={{ resource: project ? `project:${project}/config:*` : 'config:*', action: 'create' }}
          project={project}
        >
          <Button disabled={this.props.disabled} onClick={() => this.setState({ creating: true })}>
            {'+\u00a0'}
            <Translation>New</Translation>
          </Button>
        </Permission>
        {creating && (
          <CreateConfigDialog
            visible
            project={project}
            templateNames={creatableTemplates(source)}
            onSuccess={this.created}
            onClose={() => this.setState({ creating: false })}
          />
        )}
      </div>
    );
  }

  picker() {
    const { id, value, onChange, disabled, placeholder, source } = this.props;
    const { options, loading } = this.state;
    if (this.props.freeText && !source.startsWith(chartPrefix)) {
      // A typed name is kept as it is; a Config picked from the list is sent on.
      return (
        <Select.AutoComplete
          id={id}
          value={value}
          onChange={(v: any, actionType: string) => (actionType === 'change' ? onChange?.(v) : this.pick(v))}
          disabled={disabled}
          placeholder={placeholder}
          locale={locale().Select}
          dataSource={options}
          state={loading ? 'loading' : undefined}
          hasClear
          style={{ width: '100%' }}
        />
      );
    }
    if (source.startsWith(chartPrefix) || this.state.refused) {
      // A version stays free text, for a range or a chart the index lacks, and so
      // does a Config when its list was refused.
      return (
        <Select.AutoComplete
          id={id}
          value={value}
          onChange={onChange}
          disabled={disabled}
          placeholder={placeholder}
          locale={locale().Select}
          dataSource={matchingVersions(
            options.map((o) => o.value),
            value
          )}
          filterLocal={false}
          state={loading ? 'loading' : undefined}
          hasClear
          style={{ width: '100%' }}
        />
      );
    }
    return (
      <Select
        id={id}
        mode={this.props.multiple ? 'multiple' : 'single'}
        value={value}
        onChange={configScope(source) === 'namespace' ? (v: any) => this.pick(v) : onChange}
        disabled={disabled}
        placeholder={placeholder}
        locale={locale().Select}
        dataSource={options}
        state={loading ? 'loading' : undefined}
        showSearch
        hasClear
        style={{ width: '100%' }}
      />
    );
  }
}

export default OptionsFromSelect;
