import React from 'react';
import { v4 as uuid } from 'uuid';

import DefinitionCode from '../../components/DefinitionCode';
import { If } from '../../components/If';
import { dumpYAMLMap, parseYAMLMap } from '../../utils/yamlMap';
import type { YAMLMap } from '../../utils/yamlMap';

import './index.less';

type Props = {
  id?: string;
  value?: YAMLMap;
  disabled?: boolean;
  onChange?: (value?: YAMLMap) => void;
  // onError reports the editor's parse error, or '' once the text is a map
  // again, so the form can refuse to submit while it holds one.
  onError?: (error: string) => void;
};

type State = {
  containerId: string;
  // text is what the editor is given; it changes only when the value is
  // replaced from outside, so typing never resets the cursor.
  text: string;
  error: string;
};

// YAMLCode edits a free-form object as YAML. An empty editor unsets the field;
// text that is not a map shows an error and leaves the value as it was.
class YAMLCode extends React.Component<Props, State> {
  // emitted is the last value this editor sent, as JSON, to tell its own
  // changes from a value replaced by the form.
  emitted: string;
  constructor(props: Props) {
    super(props);
    this.emitted = JSON.stringify(props.value);
    this.state = { containerId: uuid(), text: dumpYAMLMap(props.value), error: '' };
  }

  componentDidUpdate() {
    const current = JSON.stringify(this.props.value);
    if (current !== this.emitted) {
      this.emitted = current;
      this.setState({ text: dumpYAMLMap(this.props.value) });
      this.setError('');
    }
  }

  setError = (error: string) => {
    if (error !== this.state.error) {
      this.setState({ error });
      this.props.onError?.(error);
    }
  };

  onEdit = (text: string) => {
    const { value, error } = parseYAMLMap(text);
    if (error) {
      this.setError(error);
      return;
    }
    this.setError('');
    this.emitted = JSON.stringify(value);
    this.props.onChange?.(value);
  };

  render() {
    const { id, disabled } = this.props;
    const { containerId, text, error } = this.state;
    return (
      <div id={id} className="yaml-code">
        <div id={containerId} className={error ? 'yaml-code-editor yaml-code-invalid' : 'yaml-code-editor'}>
          <DefinitionCode
            containerId={containerId}
            language={'yaml'}
            readOnly={disabled}
            value={text}
            onChange={this.onEdit}
          />
        </div>
        <If condition={error}>
          <div className="yaml-code-error" role="alert">
            {error}
          </div>
        </If>
      </div>
    );
  }
}

export default YAMLCode;
