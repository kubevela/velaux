/* eslint-disable @typescript-eslint/no-unused-vars */
import { openCloudShellOnHub } from '../layout/CloudShell/onHub';
import { hubBase } from '../utils/hubBase';

export default {
  namespace: 'cloudshell',
  state: {
    show: false,
  },
  reducers: {
    updateShow(state, { type, payload }) {
      return {
        ...state,
        show: payload,
      };
    },
  },
  effects: {
    *close(action, { call, put }) {
      yield put({ type: 'updateShow', payload: false });
    },
    *open(action, { call, put }) {
      // Through a Global Portal, Cloud Shell opens on the hub itself.
      if (hubBase() !== '') {
        yield call(openCloudShellOnHub);
        return;
      }
      yield put({ type: 'updateShow', payload: true });
    },
  },
};
