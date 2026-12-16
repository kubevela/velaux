// Whether a generated form's field must be filled in. KubeVela's generator
// marks every struct that isn't optional required, even one whose fields all
// default, so a group asks for input only through a field in it.

import type { UIParam } from '@velaux/data';

export function needsInput(param: UIParam): boolean {
  if (!param.validate?.required) {
    return false;
  }
  if (param.uiType !== 'Group' || !param.subParameters?.length) {
    return true;
  }
  return param.subParameters.some(needsInput);
}

// alwaysOn is a group that is always set, as it isn't optional, yet has
// nothing to type: it is drawn open, with no switch to turn it off and no
// required mark.
export function alwaysOn(param: UIParam): boolean {
  return param.uiType === 'Group' && !!param.validate?.required && !needsInput(param);
}
