import { useMemo } from "react";
import { type DescService } from "@bufbuild/protobuf";
import { createConnectTransport } from "@connectrpc/connect-web";
import { Code, ConnectError, createClient, type Client } from "@connectrpc/connect";

import { generatedRegistry } from "../registry";

import { apiBaseUrl, login } from "./auth";

// This transport is going to be used throughout the app
const transport = createConnectTransport({
  baseUrl: apiBaseUrl,
  fetch: (input, init) => fetch(input, { ...init, credentials: "include" }),
  interceptors: [(next) => async (request) => {
    try {
      const response = await next(request);
      if (!response.stream) return response;
      const messages = response.message;
      return {
        ...response,
        message: (async function* () {
          try {
            yield* messages;
          } catch (error) {
            if (ConnectError.from(error).code === Code.Unauthenticated) login();
            throw error;
          }
        })(),
      };
    } catch (error) {
      if (ConnectError.from(error).code === Code.Unauthenticated) login();
      throw error;
    }
  }],
  jsonOptions: { registry: generatedRegistry },
});

export function serviceClient<T extends DescService>(service: T): Client<T> {
  return createClient(service, transport);
}

export function useClient<T extends DescService>(service: T): Client<T> {
  return useMemo(() => serviceClient(service), [service]);
}