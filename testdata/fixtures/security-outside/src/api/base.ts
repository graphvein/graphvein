import axios, { type AxiosInstance, type AxiosRequestConfig } from "axios";
import rateLimit from "axios-rate-limit";

// The base class sends every request. Its address is a parameter.
class ExternalAPI {
  protected axios: AxiosInstance;

  constructor(baseUrl: string, params: Record<string, unknown>, limited = false) {
    this.axios = axios.create({ baseURL: baseUrl, params });
    if (limited) {
      this.axios = rateLimit(this.axios, { maxRPS: 5 });
    }
  }

  protected async get<T>(endpoint: string): Promise<T> {
    const response = await this.axios.get<T>(endpoint);
    return response.data;
  }

  protected async rolling(endpoint: string, config?: AxiosRequestConfig) {
    const response = await this.axios.get(endpoint, config);
    return response.data;
  }

  protected async load(endpoint: string, config?: AxiosRequestConfig) {
    const response = await this.axios.get(endpoint, { params: config?.params });
    return response.data;
  }
}

export default ExternalAPI;
