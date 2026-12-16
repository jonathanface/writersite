import { JSX, useCallback, useEffect, useState } from "react";
import { Post } from "../types/Post";
import { NewsEntry } from "./NewsEntry";

const safeFilename = /^[A-Za-z0-9_-]+\.html$/;

export const News = () => {

    const [content, setContent] = useState<JSX.Element[] | string>("Loading...");

    const processNewsEntries = async (jsonData: Post[]) => {
        const content = [];
        let idx = 0;
        for (const data of jsonData) {
            if (!safeFilename.test(data.file)) {
                console.warn(`skipping news entry with invalid file name: ${data.file}`);
                continue;
            }
            const entryFile = `html/news/${data.file}`;
            try {
                const response = await fetch(entryFile);
                if (!response.ok) {
                    console.error(`failed to fetch ${entryFile}: ${response.status}`);
                    continue;
                }
                const html = await response.text();
                const postedDate = new Date(data.posted_on * 1000);
                content.push(<NewsEntry id={idx} htmlString={html} title={data.title} posted_on={postedDate} />)
                idx++;
            } catch (error) {
                console.error(`Error fetching ${entryFile}:`, error);
            }
        }

        setContent(content);
    }

    const fetchData = useCallback(async () => {
        try {
            const response = await fetch('/api/news');
            if (!response.ok) {
                throw new Error('something went wrong: ' + response.body);
            }
            const payload = await response.json() as Post[];
            processNewsEntries(payload)

        } catch (error: unknown) {
            console.error(error);
            setContent("The site is experiencing technical difficulties. Please try again later.");
        }
    }, []);

    useEffect(() => {
        fetchData();
    }, [fetchData]);


    return (
        <div className={"news"}>{content}</div>
    )
}