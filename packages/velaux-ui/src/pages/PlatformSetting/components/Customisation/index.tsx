import { Button, Card, Dialog, Input, Loading, Message, Switch } from '@alifd/next';
import React from 'react';

import { getCustomisation, updateCustomisation } from '../../../../api/customisation';
import { Translation } from '../../../../components/Translation';
import i18n from '../../../../i18n';
import type { Customisation } from '../../../../services/CustomisationService';
import { customisationService } from '../../../../services/CustomisationService';
import type { Draft } from '../../../../utils/customisation';
import { previewOf } from '../../../../utils/customisation';
import { locale } from '../../../../utils/locale';
import type { Term } from '../../../../utils/terminology';
import { pluralOf } from '../../../../utils/terminology';
import './index.less';

// offeredTerms are the words the card lists to rename; the ConfigMap may hold
// others, which are listed after them, and a new one can be added.
const offeredTerms = ['Application', 'Pipeline', 'Environment', 'Target', 'Project', 'Cluster'];

type State = {
  pageTitle: string;
  logoURL: string;
  iconURL: string;
  sidebarColor: string;
  accentColor: string;
  showComingSoon: boolean;
  terms: Record<string, Term>;
  newTerm: string;
  saving: boolean;
  // loading is until the stored customisation is read; the card takes no
  // input before then, as the read would replace it.
  loading: boolean;
  // loadError is why the current customisation could not be read; until it
  // is, saving would replace what the card never saw, so it is disabled.
  loadError: string;
  // terminologyError is why the stored terminology was ignored.
  terminologyError: string;
  // warnings are which other stored values were ignored.
  warnings: string[];
  // resourceVersion is the stored version the card read, sent with a save.
  resourceVersion?: string;
  // configMap is the ConfigMap in vela-system the branding is kept in.
  configMap: string;
};

const hex = /^#([0-9a-fA-F]{3}|[0-9a-fA-F]{6})$/;

// draftOf is the part of the card's state the page previews.
const draftOf = (s: State): Draft => ({
  pageTitle: s.pageTitle,
  logoURL: s.logoURL,
  iconURL: s.iconURL,
  sidebarColor: s.sidebarColor,
  accentColor: s.accentColor,
  showComingSoon: s.showComingSoon,
});

// CustomisationCard edits how this VelaUX is branded: its logo, sidebar colours
// and terminology, kept in the ConfigMap the server names. The page shows
// the edits as they are made, and goes back to what is stored if they are
// left unsaved.
class CustomisationCard extends React.Component<{}, State> {
  // stored is the customisation as last read or saved.
  stored?: Customisation;

  constructor(props: {}) {
    super(props);
    this.state = {
      pageTitle: '',
      logoURL: '',
      iconURL: '',
      sidebarColor: '',
      accentColor: '',
      showComingSoon: false,
      terms: {},
      newTerm: '',
      saving: false,
      loading: true,
      loadError: '',
      terminologyError: '',
      configMap: '',
      warnings: [],
    };
  }

  componentDidMount() {
    getCustomisation()
      .then((c) => this.load(c || {}))
      .catch((err) => {
        const reason = (err && (err.Message || (typeof err === 'string' ? err : ''))) || '';
        this.setState({
          loading: false,
          loadError: reason || i18n.t('The customisation could not be read').toString(),
        });
      });
  }

  componentDidUpdate(_: {}, prev: State) {
    const draft = draftOf(this.state);
    const before = draftOf(prev);
    const changed = (Object.keys(draft) as (keyof Draft)[]).some((k) => draft[k] !== before[k]);
    if (this.stored && changed) {
      customisationService.set(previewOf(this.stored, draft));
    }
  }

  componentWillUnmount() {
    if (this.stored) {
      customisationService.set(this.stored);
    }
  }

  load = (c: Customisation) => {
    this.stored = c;
    this.setState({
      pageTitle: c.pageTitle || '',
      logoURL: c.logoURL || '',
      iconURL: c.iconURL || '',
      sidebarColor: c.sidebarColor || '',
      accentColor: c.accentColor || '',
      showComingSoon: !!c.showComingSoon,
      terms: c.terminology || {},
      loading: false,
      loadError: '',
      terminologyError: c.terminologyError || '',
      warnings: c.warnings || [],
      resourceVersion: c.resourceVersion,
      configMap: c.configMap || '',
    });
  };

  setTerm = (name: string, field: keyof Term, value: string) => {
    const term = { ...(this.state.terms[name] || { singular: '', plural: '' }), [field]: value };
    this.setState({ terms: { ...this.state.terms, [name]: term } });
  };

  save = (c: Customisation) => {
    this.setState({ saving: true });
    updateCustomisation({ ...c, resourceVersion: this.state.resourceVersion })
      .then((saved) => {
        if (saved) {
          customisationService.set(saved);
          this.load(saved);
          Message.success(i18n.t('Customisation saved').toString());
        }
      })
      .finally(() => this.setState({ saving: false }));
  };

  // onReset clears every value the card holds, once confirmed.
  onReset = () => {
    Dialog.confirm({
      type: 'confirm',
      content: (
        <Translation>
          Reset the page title, logo, icon, colours, terminology and coming soon items to the defaults?
        </Translation>
      ),
      onOk: () => this.save({}),
      locale: locale().Dialog,
    });
  };

  onSave = () => {
    const { pageTitle, logoURL, iconURL, sidebarColor, accentColor, showComingSoon, terms } = this.state;
    // A term is renamed only once it has a singular; its plural defaults to
    // the singular's.
    const terminology: Record<string, Term> = {};
    Object.keys(terms).forEach((name) => {
      const singular = terms[name].singular.trim();
      if (singular) {
        terminology[name] = { singular, plural: terms[name].plural.trim() || pluralOf(singular) };
      }
    });
    this.save({
      pageTitle: pageTitle.trim() || undefined,
      logoURL: logoURL.trim() || undefined,
      iconURL: iconURL.trim() || undefined,
      sidebarColor: hex.test(sidebarColor) ? sidebarColor : undefined,
      accentColor: hex.test(accentColor) ? accentColor : undefined,
      showComingSoon: showComingSoon || undefined,
      terminology,
    });
  };

  colour = (field: 'sidebarColor' | 'accentColor', label: string, fallback: string) => {
    const value = this.state[field];
    return (
      <div className="customisation-field">
        <label>
          <Translation>{label}</Translation>
        </label>
        <div className="customisation-colour">
          <input
            type="color"
            value={hex.test(value) && value.length === 7 ? value : fallback}
            onChange={(e) => this.setState({ [field]: e.target.value } as any)}
          />
          <Input
            value={value}
            placeholder={i18n.t('Default').toString()}
            onChange={(v: string) => this.setState({ [field]: v } as any)}
            hasClear
          />
        </div>
      </div>
    );
  };

  render() {
    const {
      pageTitle,
      logoURL,
      iconURL,
      showComingSoon,
      terms,
      newTerm,
      saving,
      loading,
      loadError,
      terminologyError,
      warnings,
      configMap,
    } = this.state;
    const names = [...offeredTerms, ...Object.keys(terms).filter((t) => !offeredTerms.includes(t))];
    return (
      <Loading visible={loading} style={{ display: 'block' }}>
        <Card
          className="customisation-card"
          contentHeight="auto"
          locale={locale().Card}
          title={<Translation>Customisation</Translation>}
          subTitle={<span>{configMap}</span>}
        >
          {loadError && (
            <Message type="error" className="customisation-message">
              {i18n.t('The current customisation could not be read, so saving is disabled').toString()}: {loadError}
            </Message>
          )}
          {warnings.length > 0 && (
            <Message type="warning" className="customisation-message">
              {warnings.map((w) => (
                <div key={w}>{w.charAt(0).toUpperCase() + w.slice(1)}.</div>
              ))}
              {i18n.t('A save replaces what is ignored with the values below.').toString()}
            </Message>
          )}
          <div className="customisation-grid">
            <div className="customisation-field">
              <label>
                <Translation>Page title (browser tab)</Translation>
              </label>
              <Input
                value={pageTitle}
                maxLength={100}
                placeholder="KubeVela-Make shipping applications more enjoyable."
                onChange={(v: string) => this.setState({ pageTitle: v })}
                hasClear
              />
            </div>
            <div />
            <div className="customisation-field">
              <label>
                <Translation>Logo URL</Translation>
              </label>
              <Input
                value={logoURL}
                placeholder="https://example.com/logo.svg"
                onChange={(v: string) => this.setState({ logoURL: v })}
                hasClear
              />
              {logoURL && <img className="customisation-preview" src={logoURL} />}
            </div>
            <div className="customisation-field">
              <label>
                <Translation>Icon URL (minimised sidebar)</Translation>
              </label>
              <Input
                value={iconURL}
                placeholder="https://example.com/icon.svg"
                onChange={(v: string) => this.setState({ iconURL: v })}
                hasClear
              />
              {iconURL && <img className="customisation-preview icon" src={iconURL} />}
            </div>
            {this.colour('sidebarColor', 'Sidebar colour', '#111827')}
            {this.colour('accentColor', 'Accent colour', '#3b82f6')}
            <div className="customisation-field">
              <label>
                <Translation>Show coming soon</Translation>
              </label>
              <div className="customisation-switch">
                <Switch checked={showComingSoon} onChange={(v: boolean) => this.setState({ showComingSoon: v })} />
                <span>
                  <Translation>List the menu items not built yet, greyed out</Translation>
                </span>
              </div>
            </div>
          </div>

          {terminologyError && (
            <Message type="warning" className="customisation-message">
              {terminologyError.charAt(0).toUpperCase() + terminologyError.slice(1)}.{' '}
              {i18n.t('It is ignored until you save; saving replaces it with the terms below.').toString()}
            </Message>
          )}
          <table className="customisation-terms">
            <thead>
              <tr>
                <th>{i18n.t('Term').toString()}</th>
                <th>{i18n.t('Singular').toString()}</th>
                <th>{i18n.t('Plural').toString()}</th>
              </tr>
            </thead>
            <tbody>
              {names.map((name) => (
                <tr key={name}>
                  {/* The default word itself, untranslated, so it is never shown renamed. */}
                  <td className="customisation-term-name">{name}</td>
                  <td>
                    <Input
                      value={terms[name]?.singular || ''}
                      placeholder={name}
                      onChange={(v: string) => this.setTerm(name, 'singular', v)}
                    />
                  </td>
                  <td>
                    <Input
                      value={terms[name]?.plural || ''}
                      placeholder={terms[name]?.singular ? pluralOf(terms[name].singular) : pluralOf(name)}
                      onChange={(v: string) => this.setTerm(name, 'plural', v)}
                    />
                  </td>
                </tr>
              ))}
              <tr>
                <td colSpan={3}>
                  <div className="customisation-new-term">
                    <Input
                      value={newTerm}
                      placeholder={i18n.t('Another word to rename, e.g. Addon').toString()}
                      onChange={(v: string) => this.setState({ newTerm: v })}
                    />
                    <Button
                      disabled={!/^[A-Z][a-zA-Z]*$/.test(newTerm) || names.includes(newTerm)}
                      onClick={() =>
                        this.setState({ newTerm: '', terms: { ...terms, [newTerm]: { singular: '', plural: '' } } })
                      }
                    >
                      <Translation>Add</Translation>
                    </Button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>

          <div className="customisation-actions">
            <Button onClick={this.onReset} disabled={saving || !!loadError}>
              <Translation>Reset to defaults</Translation>
            </Button>
            <Button type="primary" onClick={this.onSave} loading={saving} disabled={!!loadError}>
              <Translation>Save</Translation>
            </Button>
          </div>
        </Card>
      </Loading>
    );
  }
}

export default CustomisationCard;
