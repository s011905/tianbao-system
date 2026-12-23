// Empty client entry for @local/plugin-tianbao-guard (server-only plugin).
//
// This plugin has no client-side code: it serves its own UI via the
// /tianbao, /tianbao-portal and /tianbao-admin.js routes (see dist/server/index.js).
//
// NocoBase's frontend always tries to load
//   /static/plugins/@local/plugin-tianbao-guard/dist/client/index.js
// for every enabled plugin. Without this file the request 404s and the whole
// admin frontend crashes. This stub exports a minimal no-op plugin subclass
// so the loader gets a 200 and a valid module.
//
// Must use native ES6 class syntax to extend @nocobase/client's Plugin:
// Plugin is a compiled ES6 class, so ES5 prototype-chain tricks
// (Object.create + .apply/.call) throw "Class constructor ... cannot be
// invoked without 'new'".
(function (global) {
  'use strict';
  if (typeof define === 'function' && define.amd) {
    define('@local/plugin-tianbao-guard', ['@nocobase/client'], function (client) {
      var Plugin = (client && client.Plugin) || function Plugin() {};

      var EmptyPlugin = class EmptyPlugin extends Plugin {
        afterAdd() {}
        beforeLoad() {}
        async load() {}
      };

      return EmptyPlugin;
    });
  }
})(typeof self !== 'undefined' ? self : this);
