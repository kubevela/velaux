// wantsCustomError is whether a call's caller handles its own errors, asked
// for in the call's options or by the caller; many calls pass no options.
export const wantsCustomError = (params?: { customError?: boolean } | null, customError?: boolean) =>
  Boolean(params?.customError || customError);
