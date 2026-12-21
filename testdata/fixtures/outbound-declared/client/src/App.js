import axios from "axios";

export async function fetchPosts() {
  const res = await axios.get(`${process.env.REACT_APP_API}/posts`);
  return res.data;
}
