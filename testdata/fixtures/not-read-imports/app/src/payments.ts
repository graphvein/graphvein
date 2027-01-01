// FN-I1: SDKs of outside systems, one of them by a pattern.
import Stripe from "stripe";

export const stripe = new Stripe("");
export const files = () => import("@aws-sdk/client-s3");
