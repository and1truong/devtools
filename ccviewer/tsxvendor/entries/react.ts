// The one copy of React in a TSX artifact (spec 10 section 10, step 5). The
// import map of wrapper.html points react, react/jsx-runtime, react-dom and
// react-dom/client at the file built from this, so every name of the four is a
// named export of it. build.ts fails if a package gained one that is missing
// below.

import React from "react";
import jsxRuntime from "react/jsx-runtime";
import ReactDOM from "react-dom";
import ReactDOMClient from "react-dom/client";

/** Each package by itself, for the code of the artifact. */
export const __packages = {
  react: React,
  "react/jsx-runtime": jsxRuntime,
  "react-dom": ReactDOM,
  "react-dom/client": ReactDOMClient,
};

// The names the four share (version, Fragment) have the same value in each.
const all: Record<string, unknown> = { ...React, ...jsxRuntime, ...ReactDOM, ...ReactDOMClient };

// For the libraries that import a default.
export default all;

export const {
  Activity,
  Children,
  Component,
  Fragment,
  Profiler,
  PureComponent,
  StrictMode,
  Suspense,
  ViewTransition,
  __CLIENT_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE,
  __COMPILER_RUNTIME,
  __DOM_INTERNALS_DO_NOT_USE_OR_WARN_USERS_THEY_CANNOT_UPGRADE,
  addTransitionType,
  browser,
  cache,
  cacheSignal,
  cloneElement,
  createContext,
  createElement,
  createPortal,
  createRef,
  createRoot,
  flushSync,
  forwardRef,
  hydrateRoot,
  isValidElement,
  jsx,
  jsxs,
  lazy,
  memo,
  preconnect,
  prefetchDNS,
  preinit,
  preinitModule,
  preload,
  preloadModule,
  requestFormReset,
  startTransition,
  unstable_batchedUpdates,
  unstable_useCacheRefresh,
  use,
  useActionState,
  useCallback,
  useContext,
  useDebugValue,
  useDeferredValue,
  useEffect,
  useEffectEvent,
  useFormState,
  useFormStatus,
  useId,
  useImperativeHandle,
  useInsertionEffect,
  useLayoutEffect,
  useMemo,
  useOptimistic,
  useReducer,
  useRef,
  useState,
  useSyncExternalStore,
  useTransition,
  version,
} = all;
