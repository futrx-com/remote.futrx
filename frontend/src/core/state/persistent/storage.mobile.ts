import AsyncStorage from "@react-native-async-storage/async-storage";

export const storage = {
  getItem: (key: string) => AsyncStorage.getItem(key),
  setItem: (key: string, value: string) => AsyncStorage.setItem(key, value),
  async removeItem(key: string) {
    await AsyncStorage.removeItem(key);
  },
};
